{{- define "to_millicores" -}}
  {{- $value := toString . -}}
  {{- if hasSuffix "m" $value -}}
    {{ trimSuffix "m" $value }}
  {{- else -}}
    {{ mulf $value 1000 }}
  {{- end -}}
{{- end -}}

{{/*
Renders "true" when DECLARATIVE_TENANT_ENABLED is true (a boolean or a string in any case) and nothing otherwise, so
`include` is falsy when the flag is off. Tenants are then declared at deploy time: this service serves the
tenant-manager and site-management APIs, and the two microservices are not installed.
*/}}
{{- define "core-legacy-api.declarativeTenantEnabled" -}}
{{- if eq (lower (toString .Values.DECLARATIVE_TENANT_ENABLED)) "true" }}true{{ end -}}
{{- end -}}

{{/*
Renders "true" for the Istio service mesh, where gateway routes are HTTPRoute resources. In the Core mesh the
control-plane holds the routes.
*/}}
{{- define "core-legacy-api.istio" -}}
{{- if eq (lower (toString .Values.SERVICE_MESH_TYPE)) "istio" }}true{{ end -}}
{{- end -}}

