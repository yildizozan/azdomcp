{{/* Chart name (overridable). */}}
{{- define "azdomcp.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/* Fully qualified app name. */}}
{{- define "azdomcp.fullname" -}}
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

{{- define "azdomcp.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "azdomcp.labels" -}}
helm.sh/chart: {{ include "azdomcp.chart" . }}
{{ include "azdomcp.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "azdomcp.selectorLabels" -}}
app.kubernetes.io/name: {{ include "azdomcp.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "azdomcp.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "azdomcp.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{/* The full image reference; tag defaults to the chart appVersion. */}}
{{- define "azdomcp.image" -}}
{{- $tag := default .Chart.AppVersion .Values.image.tag -}}
{{- printf "%s:%s" .Values.image.repository $tag -}}
{{- end -}}

{{/* Name of the Secret that holds the PAT (existing or chart-created). */}}
{{- define "azdomcp.patSecretName" -}}
{{- if .Values.azdo.existingSecret -}}
{{- .Values.azdo.existingSecret -}}
{{- else -}}
{{- include "azdomcp.fullname" . -}}
{{- end -}}
{{- end -}}

{{- define "azdomcp.patSecretKey" -}}
{{- default "AZDO_PAT" .Values.azdo.existingSecretPatKey -}}
{{- end -}}

{{/* Container port parsed from azdo.http.addr (e.g. 0.0.0.0:8080 -> 8080). */}}
{{- define "azdomcp.httpPort" -}}
{{- .Values.azdo.http.addr | splitList ":" | last -}}
{{- end -}}
