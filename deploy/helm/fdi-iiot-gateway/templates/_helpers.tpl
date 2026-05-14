{{/*
Common template helpers.
*/}}

{{- define "fdi.fullname" -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "fdi.labels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | quote }}
{{- end -}}

{{- define "fdi.componentLabels" -}}
{{ include "fdi.labels" . }}
app.kubernetes.io/component: {{ .component }}
{{- end -}}

{{- define "fdi.image" -}}
{{ .root.Values.image.registry }}/{{ .repo }}:{{ default .root.Chart.AppVersion .root.Values.image.tag }}
{{- end -}}
