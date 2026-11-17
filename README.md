# gatewayapi-operator

Automatically manages Gateway resources based on HTTPRoute configurations.

## Features
- Creates and updates Gateways with HTTPS listeners for each HTTPRoute
- Supports IPAM zone configuration via annotations
- Automatic TLS certificate integration with cert-manager

## How It Works
1. HTTPRoutes with `gatewayapi-operator.vitistack.io/enabled: "true"` annotation are watched
2. Gateway is created/updated with HTTPS listeners for each hostname in the HTTPRoute. It is named after the parentRef.name in the HTTPRoute.
3. Listeners reference TLS certificates in format: `{hostname}-tls`
4. Gateway is deleted when no HTTPRoutes reference it anymore

## Demo

```bash
❯ cat httproute.yaml | grep parentRefs -A 3
  parentRefs:
    - name: hnet-private-argo
      sectionName: argo.example.com
      namespace: argocd
    
❯ k get gateway -A
No resources found
❯ k get httproute -A
No resources found

❯ k apply -f httproute.yaml
httproute.gateway.networking.k8s.io/operator2-test-https created

❯ k get gateway -A
NAMESPACE   NAME                CLASS   ADDRESS   PROGRAMMED   AGE
argocd      hnet-private-argo   eg                True         3s

❯ k get gateway -A -o yaml | grep allowedRoutes -A 10
    - allowedRoutes:
        namespaces:
          from: All
      hostname: argo.example.com
      name: argo.example.com
      port: 443
      protocol: HTTPS
      tls:
        certificateRefs:
        - group: ""
          kind: Secret
```

## Configuration

### HTTPRoute Annotations

| Annotation | Description | Mirrored to gateway? |Default on gateway if not specified |
|---|---|---|---|
| `gatewayapi-operator.vitistack.io/enabled` | Required to enable operator management | No | Not applied |
| `gatewayapi-operator.vitistack.io/cluster-issuer` | cert-manager cluster issuer | Yes | `internpki` |
| `ipam.vitistack.io/zone` | IPAM zone for the gateway | Yes | `hnet-private` |
| `ipam.vitistack.io/address` | Request a specific IP address. Mirrored to the gateway's `spec.infrastructure.annotations` | Yes | Not applied |
| `ipam.vitistack.io/secret` | Kubernetes Secret name IPAM should use, e.g. `ipam-secret` | Yes | Not applied |
| `dns.nhn.no/ignore` | Set to `"true"` to stop DNS updates for this HTTPRoute | Yes | Not applied |
| `dns.nhn.no/override-infrastructure` | JSON specifying which DNS infrastructure to use, e.g. `'{"infrastructure":["<infrastructure>"]}'` | Yes | Not applied |
| `dns.nhn.no/override-ttl` | Override the default TTL for the DNS zone (seconds) | Yes | Not applied |

### Annotations on the Envoy pods
Up to eight HTTPRoute annotations can be mirrored to the gateway's `spec.infrastructure.annotations`, which
Envoy Gateway puts on the shared Envoy pods. The keys are configured with the Helm value `envoy.podAnnotations`
(operator flag `--envoy-pod-annotations`). By default no annotations are mirrored. Only exact keys are
supported, not prefixes, and `ipam.vitistack.io/` keys are reserved. All routes on a gateway must use the same
value for a key, and changing a value restarts the gateway's Envoy pods.

The operator refuses to start if more than 8 keys are configured. Gateway API allows at most 16 entries in
`spec.infrastructure.annotations`, and the operator uses up to 5 of them for IPAM (`zone`, `ip-family`,
`addresses`, `secret`, `retention-period-days`). That leaves a technical ceiling of 11; the limit of 8 keeps a margin
below it so new IPAM settings can be added without Gateway updates being rejected.

Values longer than 4096 characters (the Gateway API limit) are rejected by the webhook and skipped by the
controller with a `Warning` event. The operator records the keys it wrote in the Gateway annotation
`gatewayapi-operator.vitistack.io/envoy-pod-annotations`, so keys removed from `envoy.podAnnotations` (or the
whole feature being disabled) are cleaned up from existing Gateways and Envoy pods.

When a route stops being managed by the operator (`gatewayapi-operator.vitistack.io/enabled` removed or set to
`"false"`), its values are not removed immediately. They are cleaned up the next time the Gateway is synchronized,
when another route on the same Gateway changes or at the operator's periodic resync. If it was the only route on
the Gateway, the Gateway is left unchanged, the same as its listeners.

```yaml
envoy:
  podAnnotations:
    - nhn.no/splunkIndex
    - nhn.no/splunkSourcetype
```




### Argocd Project:
```
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: gatewayapi-operator
  namespace: argocd
spec:
  project: nhn-tooling
  source:
    repoURL: ncr.sky.nhn.no/ghcr/norskhelsenett/helm
    targetRevision: 0.*
    helm:
      valueFiles:
        - values.yaml
    chart: gatewayapi-operator
  destination:
    server: https://kubernetes.default.svc
    namespace: gatewayapi-operator-system
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
    syncOptions:
      - CreateNamespace=true
```


## Limitations
1. Multiple httproutes with differemt cluster-issuer annotation referencing the same gateway is not possible. Create a new gateway per cluster-issuer
2. Multiple httproutes with different ipam.vitistack.io/zone annotation is not possible. Create a new gateway per IPAM zone.
3. Redirect and BackendTLSPolicy must be configured manually. It is not supported yet.


### Configuring redirect:
https://gateway.envoyproxy.io/docs/tasks/traffic/http-redirect/

### Configuring BackendTLSPolicy
https://gateway.envoyproxy.io/docs/api/gateway_api/backendtlspolicy/



# License

Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
