package pkg

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/nikhilsbhat/common/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/cli-runtime/pkg/resource"
	"k8s.io/client-go/rest"
	cmdutil "k8s.io/kubectl/pkg/cmd/util"
)

// ResourceResult contains a masked comparison. Empty Live identifies a missing resource.
// It must not be written to Kubernetes status or metric labels.
type ResourceResult struct {
	Name             string   `json:"name"`
	Missing          bool     `json:"missing"`
	Drifted          bool     `json:"drifted"`
	Live             string   `json:"live"`
	Merged           string   `json:"merged"`
	ExtraKeyFindings []string `json:"extra_key_findings,omitempty"`
}

// Compare previews applying a release manifest using the same Go engine as the CLI.
// All mutations are server-side dry runs. Secrets are always masked. No subprocesses
// or output formatting are performed; on failure no partial result is returned.
func Compare(ctx context.Context, config genericclioptions.RESTClientGetter, namespace, manifest string) ([]ResourceResult, error) {
	return CompareWithOptions(ctx, config, namespace, manifest, CompareOptions{})
}

// CompareOptions controls explicit opt-in support for cluster-scoped resources.
type CompareOptions struct {
	AllowClusterScoped bool
}

// ResourceScopeError contains only resource identity and a scope restriction.
type ResourceScopeError struct {
	Kind             string
	Name             string
	Namespace        string
	ReleaseNamespace string
	ClusterScoped    bool
}

func (err *ResourceScopeError) Error() string {
	if err.ClusterScoped {
		return fmt.Sprintf("cluster-scoped %s %s requires allow-cluster-scoped", err.Kind, err.Name)
	}

	return fmt.Sprintf("%s %s in namespace %s is outside release namespace %s", err.Kind, err.Name, err.Namespace, err.ReleaseNamespace)
}

// ResourceError adds resource identity while retaining the underlying API error.
// Its full error text is intended for CLI callers, never Kubernetes status.
type ResourceError struct {
	Kind      string
	Name      string
	Namespace string
	Err       error
}

func (err *ResourceError) Error() string {
	return fmt.Sprintf("check %s %s/%s: %v", err.Kind, err.Namespace, err.Name, err.Err)
}

func (err *ResourceError) Unwrap() error { return err.Err }

// CompareWithOptions shares the CLI's dry-run engine. Cluster resources require
// explicit opt-in; foreign-namespace resources are always rejected.
func CompareWithOptions(ctx context.Context, config genericclioptions.RESTClientGetter,
	namespace, manifest string, options CompareOptions,
) ([]ResourceResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	factory := cmdutil.NewFactory(contextConfig{RESTClientGetter: config, ctx: ctx})
	result := factory.NewBuilder().Unstructured().NamespaceParam(namespace).DefaultNamespace().
		Stream(strings.NewReader(manifest), "release").Flatten().Do()

	infos, err := result.Infos()
	if err != nil {
		return nil, fmt.Errorf("decode release: %w", err)
	}

	for _, info := range infos {
		if err = validateResourceScope(info, namespace, options); err != nil {
			return nil, err
		}
	}

	pairs, err := collectObjectDiffs(resource.InfoListVisitor(infos), factory, false)
	if err != nil {
		return nil, fmt.Errorf("compare release: %w", err)
	}

	if err = ctx.Err(); err != nil {
		return nil, err
	}

	results := make([]ResourceResult, 0, len(pairs))

	for _, pair := range pairs {
		results = append(results, ResourceResult{
			Name: pair.name, Missing: pair.live == "", Drifted: pair.live != pair.merged || len(pair.extraKeys) > 0,
			Live: pair.live, Merged: pair.merged, ExtraKeyFindings: pair.extraKeys,
		})
	}

	return results, nil
}

func validateResourceScope(info *resource.Info, namespace string, options CompareOptions) error {
	clusterScoped := info.Mapping.Scope.Name() == meta.RESTScopeNameRoot

	if (clusterScoped && !options.AllowClusterScoped) || (!clusterScoped && info.Namespace != namespace) {
		return &ResourceScopeError{
			Kind:             info.Mapping.GroupVersionKind.Kind,
			Name:             info.Name,
			Namespace:        info.Namespace,
			ReleaseNamespace: namespace,
			ClusterScoped:    clusterScoped,
		}
	}

	return nil
}

type contextConfig struct {
	genericclioptions.RESTClientGetter

	ctx context.Context //nolint:containedctx // RESTClientGetter has no context parameter; this adapter is scoped to one scan.
}

func (config contextConfig) ToRESTConfig() (*rest.Config, error) {
	client, err := config.RESTClientGetter.ToRESTConfig()
	if err != nil {
		return nil, err
	}

	client = rest.CopyConfig(client)
	client.Wrap(func(transport http.RoundTripper) http.RoundTripper {
		return contextTransport{transport: transport, ctx: config.ctx}
	})

	return client, nil
}

type contextTransport struct {
	transport http.RoundTripper
	ctx       context.Context //nolint:containedctx // The transport binds upstream requests to the scan's cancellation context.
}

func (transport contextTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		if request.URL.Query().Get("dryRun") != "All" {
			return nil, &errors.CommonError{Message: "refusing mutation without dryRun=All"}
		}
	}

	return transport.transport.RoundTrip(request.Clone(transport.ctx))
}
