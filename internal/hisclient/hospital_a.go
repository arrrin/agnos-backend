// Package hisclient adapts external Hospital Information Systems to the
// middleware's own patient model. One implementation exists today (Hospital A);
// the Client interface is the seam where more hospitals get plugged in.
package hisclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
)

// Client fetches a patient record from a hospital's HIS.
type Client interface {
	// SearchPatient looks a patient up by national id or passport id.
	// It returns domain.ErrNotFound when the HIS has no such patient and
	// domain.ErrUpstreamHIS when the HIS itself failed.
	SearchPatient(ctx context.Context, id string) (*PatientPayload, error)
}

// PatientPayload mirrors the response body documented for
// GET https://hospital-a.api.co.th/patient/search/{id}.
type PatientPayload struct {
	FirstNameTH  string `json:"first_name_th"`
	MiddleNameTH string `json:"middle_name_th"`
	LastNameTH   string `json:"last_name_th"`
	FirstNameEN  string `json:"first_name_en"`
	MiddleNameEN string `json:"middle_name_en"`
	LastNameEN   string `json:"last_name_en"`
	DateOfBirth  string `json:"date_of_birth"`
	PatientHN    string `json:"patient_hn"`
	NationalID   string `json:"national_id"`
	PassportID   string `json:"passport_id"`
	PhoneNumber  string `json:"phone_number"`
	Email        string `json:"email"`
	Gender       string `json:"gender"`
}

// maxResponseBytes caps how much of an upstream response we are willing to read.
const maxResponseBytes = 1 << 20 // 1 MiB

// HospitalAClient is the HTTP implementation of Client for Hospital A.
type HospitalAClient struct {
	baseURL string
	http    *http.Client
}

// NewHospitalAClient builds a client against baseURL (e.g.
// https://hospital-a.api.co.th) with a hard request timeout.
func NewHospitalAClient(baseURL string, timeout time.Duration) *HospitalAClient {
	return &HospitalAClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: timeout},
	}
}

// SearchPatient implements Client.
func (c *HospitalAClient) SearchPatient(ctx context.Context, id string) (*PatientPayload, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("%w: empty patient identifier", domain.ErrNotFound)
	}

	endpoint := fmt.Sprintf("%s/patient/search/%s", c.baseURL, url.PathEscape(id))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %v", domain.ErrUpstreamHIS, err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrUpstreamHIS, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, domain.ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: unexpected status %d", domain.ErrUpstreamHIS, resp.StatusCode)
	}

	var payload PatientPayload
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("%w: decode response: %v", domain.ErrUpstreamHIS, err)
	}
	// A 200 with no HN is not a usable record; treat it as a miss rather than
	// storing a patient we cannot key.
	if strings.TrimSpace(payload.PatientHN) == "" {
		return nil, domain.ErrNotFound
	}
	return &payload, nil
}
