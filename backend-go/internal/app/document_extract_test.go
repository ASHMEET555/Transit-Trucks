package app

import (
	"context"
	"testing"
	"time"
)

func TestParsePODExtractsLoadReference(t *testing.T) {
	fields := parseExtractedFields("pod", []string{"Proof of Delivery\nLoad Number: RC-9001\nSigned: yes"})
	if fields["external_ref"].Value != "RC-9001" {
		t.Fatalf("expected POD load reference, got %+v", fields["external_ref"])
	}
	if fields["signed"].Value != "yes" {
		t.Fatalf("expected signed yes, got %+v", fields["signed"])
	}
}

func TestExtractDocumentTextHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := extractDocumentText(ctx, "missing.pdf", "application/pdf")
	if err == nil {
		t.Fatal("expected canceled context to stop extraction")
	}
}

func TestExtractDocumentTextHonorsDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	_, err := extractDocumentText(ctx, "missing.pdf", "image/png")
	if err == nil {
		t.Fatal("expected deadline to stop extraction")
	}
}
