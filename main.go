package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/cert-manager/cert-manager/pkg/acme/webhook/apis/acme/v1alpha1"
	"github.com/cert-manager/cert-manager/pkg/acme/webhook/cmd"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func main() {
	groupName := os.Getenv("GROUP_NAME")
	if groupName == "" {
		log.Fatal("GROUP_NAME must be set")
	}
	cmd.RunWebhookServer(groupName, &solver{api: porkbunAPI})
}

type secretRef struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

type config struct {
	APIKeySecretRef    secretRef `json:"apiKeySecretRef"`
	SecretKeySecretRef secretRef `json:"secretKeySecretRef"`
}

type solver struct {
	kube kubernetes.Interface
	api  string
}

func (s *solver) Name() string { return "porkbun" }

func (s *solver) Initialize(c *rest.Config, _ <-chan struct{}) error {
	kube, err := kubernetes.NewForConfig(c)
	s.kube = kube
	return err
}

func (s *solver) Present(ch *v1alpha1.ChallengeRequest) error {
	p, domain, name, err := s.porkbun(ch)
	if err != nil {
		return err
	}
	records, err := p.txtRecords(domain, name)
	if err != nil {
		return err
	}
	for _, r := range records {
		if r.Content == ch.Key {
			return nil
		}
	}
	log.Printf("creating TXT %s in %s", name, domain)
	return p.createTXT(domain, name, ch.Key)
}

func (s *solver) CleanUp(ch *v1alpha1.ChallengeRequest) error {
	p, domain, name, err := s.porkbun(ch)
	if err != nil {
		return err
	}
	records, err := p.txtRecords(domain, name)
	if err != nil {
		return err
	}
	for _, r := range records {
		if r.Content != ch.Key {
			continue
		}
		log.Printf("deleting TXT %s in %s (id %s)", name, domain, r.ID)
		if err := p.delete(domain, r.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *solver) porkbun(ch *v1alpha1.ChallengeRequest) (p porkbun, domain, name string, err error) {
	var cfg config
	if ch.Config == nil {
		return p, "", "", fmt.Errorf("solver config is empty")
	}
	if err := json.Unmarshal(ch.Config.Raw, &cfg); err != nil {
		return p, "", "", fmt.Errorf("decoding solver config: %w", err)
	}
	p.url = s.api
	if p.apiKey, err = s.secret(ch.ResourceNamespace, cfg.APIKeySecretRef); err != nil {
		return p, "", "", err
	}
	if p.secretKey, err = s.secret(ch.ResourceNamespace, cfg.SecretKeySecretRef); err != nil {
		return p, "", "", err
	}
	domain = strings.TrimSuffix(ch.ResolvedZone, ".")
	name = strings.TrimSuffix(strings.TrimSuffix(ch.ResolvedFQDN, "."), domain)
	return p, domain, strings.TrimSuffix(name, "."), nil
}

func (s *solver) secret(namespace string, ref secretRef) (string, error) {
	sec, err := s.kube.CoreV1().Secrets(namespace).Get(context.TODO(), ref.Name, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("reading secret %s/%s: %w", namespace, ref.Name, err)
	}
	v, ok := sec.Data[ref.Key]
	if !ok {
		return "", fmt.Errorf("secret %s/%s has no key %q", namespace, ref.Name, ref.Key)
	}
	return strings.TrimSpace(string(v)), nil
}
