package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/cert-manager/cert-manager/pkg/acme/webhook/apis/acme/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

type fakeRecord struct {
	ID, Domain, Name, Content string
}

// fakePorkbun implements the three DNS endpoints the solver uses.
func fakePorkbun(t *testing.T) (*httptest.Server, *[]fakeRecord) {
	var records []fakeRecord
	nextID := 100
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "pk" || r.Header.Get("X-Secret-API-Key") != "sk" {
			reply(t, w, map[string]string{"status": "ERROR", "code": "INVALID_API_KEY"})
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/dns/"), "/")
		switch parts[0] {
		case "retrieveByNameType":
			out := []map[string]string{}
			for _, rec := range records {
				if rec.Domain == parts[1] && parts[2] == "TXT" && rec.Name == parts[3] {
					out = append(out, map[string]string{"id": rec.ID, "content": rec.Content})
				}
			}
			reply(t, w, map[string]any{"status": "SUCCESS", "records": out})
		case "create":
			var body struct{ Name, Type, Content string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decoding create body: %v", err)
			}
			nextID++
			records = append(records, fakeRecord{strconv.Itoa(nextID), parts[1], body.Name, body.Content})
			reply(t, w, map[string]any{"status": "SUCCESS", "id": nextID})
		case "delete":
			for i, rec := range records {
				if rec.Domain == parts[1] && rec.ID == parts[2] {
					records = append(records[:i], records[i+1:]...)
					reply(t, w, map[string]string{"status": "SUCCESS"})
					return
				}
			}
			reply(t, w, map[string]string{"status": "ERROR", "code": "NOT_FOUND"})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &records
}

func reply(t *testing.T, w http.ResponseWriter, v any) {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encoding fake response: %v", err)
	}
}

func challenge(key string) *v1alpha1.ChallengeRequest {
	return &v1alpha1.ChallengeRequest{
		ResolvedFQDN:      "_acme-challenge.wantguns.dev.",
		ResolvedZone:      "wantguns.dev.",
		ResourceNamespace: "cert-manager",
		Key:               key,
		Config: &apiextensionsv1.JSON{Raw: []byte(`{
			"apiKeySecretRef": {"name": "porkbun", "key": "PORKBUN_API_KEY"},
			"secretKeySecretRef": {"name": "porkbun", "key": "PORKBUN_SECRET_KEY"}}`)},
	}
}

func TestPresentAndCleanUp(t *testing.T) {
	srv, records := fakePorkbun(t)
	kube := fake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "porkbun", Namespace: "cert-manager"},
		Data:       map[string][]byte{"PORKBUN_API_KEY": []byte("pk\n"), "PORKBUN_SECRET_KEY": []byte("sk")},
	})
	s := &solver{kube: kube, api: srv.URL}

	// A wildcard and an apex cert share the same challenge name with different keys.
	for _, key := range []string{"apex", "wildcard", "apex"} {
		if err := s.Present(challenge(key)); err != nil {
			t.Fatalf("Present(%s): %v", key, err)
		}
	}
	if len(*records) != 2 {
		t.Fatalf("want 2 records after presenting twice, got %v", *records)
	}
	if r := (*records)[0]; r.Domain != "wantguns.dev" || r.Name != "_acme-challenge" {
		t.Fatalf("record created at wrong name: %+v", r)
	}

	if err := s.CleanUp(challenge("apex")); err != nil {
		t.Fatalf("CleanUp: %v", err)
	}
	if len(*records) != 1 || (*records)[0].Content != "wildcard" {
		t.Fatalf("CleanUp removed the wrong records: %v", *records)
	}
	if err := s.CleanUp(challenge("apex")); err != nil {
		t.Fatalf("second CleanUp should be a no-op: %v", err)
	}
}

func TestAPIError(t *testing.T) {
	srv, _ := fakePorkbun(t)
	kube := fake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "porkbun", Namespace: "cert-manager"},
		Data:       map[string][]byte{"PORKBUN_API_KEY": []byte("wrong"), "PORKBUN_SECRET_KEY": []byte("sk")},
	})
	s := &solver{kube: kube, api: srv.URL}
	err := s.Present(challenge("k"))
	if err == nil || !strings.Contains(err.Error(), "INVALID_API_KEY") {
		t.Fatalf("want INVALID_API_KEY error, got %v", err)
	}
}
