package controller

import (
	"testing"

	"github.com/NorskHelsenett/gatewayapi-operator/internal/annotations"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

func TestBuildInfrastructureAnnotationsIncludesIPAMSecret(t *testing.T) {
	got := buildInfrastructureAnnotations("hnet-private", "ipv4", "", "ipam-secret", "")

	if got[annotations.AnnotationIPAMSecret] != gatewayv1.AnnotationValue("ipam-secret") {
		t.Fatalf("expected IPAM secret annotation %q, got %q", "ipam-secret", got[annotations.AnnotationIPAMSecret])
	}
}
