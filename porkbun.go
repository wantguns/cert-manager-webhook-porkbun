package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const porkbunAPI = "https://api.porkbun.com/api/json/v3"

var httpClient = &http.Client{Timeout: 30 * time.Second}

type porkbun struct {
	url, apiKey, secretKey string
}

type record struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

func (p porkbun) txtRecords(domain, name string) ([]record, error) {
	var out struct{ Records []record }
	err := p.call("/dns/retrieveByNameType/"+domain+"/TXT/"+name, nil, &out)
	return out.Records, err
}

func (p porkbun) createTXT(domain, name, content string) error {
	body := map[string]any{"name": name, "type": "TXT", "content": content, "ttl": 600}
	return p.call("/dns/create/"+domain, body, nil)
}

func (p porkbun) delete(domain, id string) error {
	return p.call("/dns/delete/"+domain+"/"+id, nil, nil)
}

func (p porkbun) call(path string, body map[string]any, out any) error {
	if body == nil {
		body = map[string]any{}
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, p.url+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", p.apiKey)
	req.Header.Set("X-Secret-API-Key", p.secretKey)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return fmt.Errorf("porkbun %s: %s: decoding response: %w", path, resp.Status, err)
	}
	var status struct{ Status, Code, Message string }
	if err := json.Unmarshal(raw, &status); err != nil {
		return fmt.Errorf("porkbun %s: %s: %w", path, resp.Status, err)
	}
	if status.Status != "SUCCESS" {
		return fmt.Errorf("porkbun %s: %s: %s %s", path, resp.Status, status.Code, status.Message)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}
