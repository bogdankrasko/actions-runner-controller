# Isovalent downstream controller changes

This fork is the source of truth for the ARC controller behavior used by the
Isovalent hosted-runner clusters. Build controller images, Helm charts, and CRDs
from the same immutable commit. Do not apply a second patch during the build.

The downstream controller changes:

- synchronize `runnerScaleSetLabels` with the existing GitHub runner scale set
  and record a stable hash only after the Actions API update succeeds;
- treat Kubernetes API-normalized nil and empty runner/listener fields as
  equivalent, avoiding repeated reconciliation for semantically identical
  resources;
- use configured listener image pull secrets for both creation and drift
  detection;
- preserve metadata owned by other controllers or users and leave the
  `EphemeralRunnerSet` integrity hash under its owning controller.

The fork also retains newer upstream fixes added after the original downstream
base commit. The regression tests under `controllers/actions.github.com`
exercise label updates, metadata ownership, API normalization, listener pull
secrets, and in-place runner image updates.

## Building artifacts

Use the normal multi-architecture controller build from this repository. Set
the controller `VERSION` to the same application version passed to both Helm
charts. Give downstream chart packages a unique prerelease version with Helm's
`--version` and `--app-version` flags instead of editing the upstream
`Chart.yaml` files.

Publish these artifacts from one commit:

- `gha-runner-scale-set-controller` for `linux/amd64` and `linux/arm64`;
- `gha-runner-scale-set-controller` and `gha-runner-scale-set` charts;
- the four ARC scale-set CRDs contained in the controller chart.

The Terraform deployment must pin the image tag, both chart versions, and CRD
source reference to that commit's artifact set. Validate changes with:

```shell
gofmt -w controllers/actions.github.com
go vet ./controllers/actions.github.com
make setup-envtest
make test
helm lint charts/gha-runner-scale-set-controller
helm lint charts/gha-runner-scale-set
```
