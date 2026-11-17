package validations

import (
	"fmt"

	"github.com/NorskHelsenett/gatewayapi-operator/internal/annotations"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

func ValidateIPAMSecret(httproute *gatewayv1.HTTPRoute, gateway *gatewayv1.Gateway) error {
	if gateway == nil {
		return nil
	}

	httprouteSecret := httproute.GetAnnotations()[annotations.AnnotationIPAMSecret]
	gatewaySecret := ""
	if gateway.Spec.Infrastructure != nil && gateway.Spec.Infrastructure.Annotations != nil {
		gatewaySecret = string(gateway.Spec.Infrastructure.Annotations[annotations.AnnotationIPAMSecret])
	}

	if httprouteSecret != gatewaySecret {
		return fmt.Errorf("HTTPRoute %s annotation %q conflicts with existing Gateway %s/%s (has %q)",
			annotations.AnnotationIPAMSecret, httprouteSecret, gateway.Namespace, gateway.Name, gatewaySecret)
	}

	return nil
}
