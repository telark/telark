# telark-crds

![Version: 0.2.0](https://img.shields.io/badge/Version-0.2.0-informational?style=flat-square) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square) ![AppVersion: 0.3.0](https://img.shields.io/badge/AppVersion-0.3.0-informational?style=flat-square)

Telark custom resource definitions. Bundled by the telark chart, or installed standalone.

**Homepage:** <https://telark.io>

## Maintainers

| Name | Email | Url |
| ---- | ------ | --- |
| telark | <contact@telark.io> | <https://github.com/telark> |

## Source Code

* <https://github.com/telark/telark>

## Requirements

Kubernetes: `>=1.34.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| app.name | string | `"telark"` |  |
| app.namespace | string | `"telark"` |  |
| features.protectionPlans.enabled | bool | `false` |  |
| features.rbac.enabled | bool | `false` |  |

