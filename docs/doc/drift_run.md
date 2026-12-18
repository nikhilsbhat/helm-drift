## drift run

Identifies drifts from a selected chart or release.

### Synopsis

It lists all configuration drifts that are part of the specified chart or release, if one exists.
Use --diff-backend=go to compare either manifest source without kubectl or system diff.
The Go backend is experimental; kubectl remains the default.
Both backends report undeclared keys in Secrets and ConfigMaps, even if an apply would preserve them.

```
drift run [RELEASE] [CHART] [flags]
```

### Examples

```
helm drift run prometheus-standalone path/to/chart/prometheus-standalone -f ~/path/to/override-config.yaml
helm drift run prometheus-standalone --from-release
helm drift run prometheus-standalone ./chart -n monitoring -f values.yaml --diff-backend=go
helm drift run prometheus-standalone -n monitoring --from-release --diff-backend=go
```

Use `-o table --drift-only` to show only rows with drift. The summary still counts all checked entries.
Table output exits `0` when the check completes, even if its status is `FAILED`. Operational errors still exit nonzero.

### Extra Keys

No flag is needed to detect live-only keys in Helm-declared Secrets and ConfigMaps.
Use detailed output to see which keys were added. Secret values stay masked unless
`--show-secrets` is set. See [extra-key detection and per-key exceptions](../../README.md#extra-keys-in-secrets-and-configmaps).

### Options

```
      --consider-hooks                      when this is enabled, the flag 'ignore-hooks' holds no value
      --custom-diff KUBECTL_EXTERNAL_DIFF   custom diff command to use instead of default, the command passed here would be set under KUBECTL_EXTERNAL_DIFF.More information can be found here https://kubernetes.io/docs/reference/generated/kubectl/kubectl-commands#diff
      --diff-backend string                 diff backend: kubectl or go (experimental) (default "kubectl")
  -d, --disable-error-on-drift              exit 0 when drift is found in default text output; table, JSON, and YAML already do so
      --drift-only                          show only rows with drift (requires --output table)
      --from-release                        enable the flag to identify drifts from a release instead (disabled by default, works with command 'run' not with 'all')
  -h, --help                                help for run
      --ignore-hooks strings                list of hooks to ignore while identifying the drifts (default [hook-succeeded,hook-failed])
      --ignore-hpa-changes                  when enabled, the drifts caused on workload due to hpa scaling would be ignored
      --kind strings                        kubernetes resource names to limit the drift identification (--kind takes higher precedence over --name)
      --limit-threads int                   limit the number of concurrent diff operations. This helps in batching tasks efficiently without overwhelming system resources. By default, it is set to match the number of manifests present in the Helm chart or release.
      --name string                         name of the kubernetes resource to limit the drift identification
  -o, --output string                       the format to which the output should be rendered to, it should be one of yaml|json|table, if nothing specified it sets to default
      --regex string                        regex used to split helm template rendered (default "---\\n# Source:\\s.*.")
      --show-secrets                        show unmasked Secret values in drift output (kubectl backend requires support for --show-secrets)
      --skip strings                        kubernetes resource names to skip the drift identification (ex: --skip Deployments)
      --skip-cleaning                       enable the flag to skip cleaning the manifests rendered on to disk
      --skip-validation                     enable the flag if prerequisite validation needs to be skipped
      --temp-path string                    directory for rendered manifests used by either diff backend (default "/Users/nikhil.bhat/.helm-drift/templates")
```

### Options inherited from parent commands

```
      --concurrency int          number of objects to process in parallel per diff operation (default 1)
  -l, --log-level string         log level for the plugin helm drift (defaults to info) (default "info")
      --no-color                 enabling this would render output with no color
      --revision int             revision of your release from which the drifts to be detected
      --set stringArray          set values on the command line (can specify multiple or separate values with commas: key1=val1,key2=val2)
      --set-file stringArray     set values from respective files specified via the command line (can specify multiple or separate values with commas: key1=path1,key2=path2)
      --set-string stringArray   set STRING values on the command line (can specify multiple or separate values with commas: key1=val1,key2=val2)
      --skip-crds                setting this would set '--skip-crds' for helm template command while generating templates
      --skip-tests               setting this would set '--skip-tests' for helm template command while generating templates
      --validate                 setting this would set '--validate' for helm template command while generating templates
  -f, --values ValueFiles        specify values in a YAML file (can specify multiple) (default [])
      --version string           specify a version constraint for the chart version to use, the value passed here would be used to set --version for helm template command while generating templates
```

### SEE ALSO

* [drift](drift.md)	 - A utility that helps in identifying drifts in infrastructure

###### Auto generated by spf13/cobra on 13-Oct-2024
