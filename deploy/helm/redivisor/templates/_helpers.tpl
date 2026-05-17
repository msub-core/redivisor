{{/*
Expand the name of the chart.
*/}}
{{- define "redivisor.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Fully qualified app name (used for resources). Truncated to 63 chars
to satisfy DNS label limits.
*/}}
{{- define "redivisor.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "redivisor.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Standard labels applied to every object the chart creates.
*/}}
{{- define "redivisor.labels" -}}
helm.sh/chart: {{ include "redivisor.chart" . }}
{{ include "redivisor.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Selector labels — kept stable across upgrades so the Deployment can
match its Pods after a chart bump.
*/}}
{{- define "redivisor.selectorLabels" -}}
app.kubernetes.io/name: {{ include "redivisor.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "redivisor.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "redivisor.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{/*
Image reference — uses .Chart.AppVersion as the tag fallback so chart
upgrades that don't override image.tag still pick up a tested combo.
*/}}
{{- define "redivisor.image" -}}
{{- $tag := default .Chart.AppVersion .Values.image.tag -}}
{{- printf "%s:%s" .Values.image.repository $tag -}}
{{- end -}}
