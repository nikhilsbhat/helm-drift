package pkg

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	drifterrors "github.com/nikhilsbhat/helm-drift/pkg/errors"
	"github.com/pmezard/go-difflib/difflib"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/cli-runtime/pkg/genericiooptions"
	"k8s.io/cli-runtime/pkg/resource"
	"k8s.io/client-go/openapi3"
	"k8s.io/kubectl/pkg/cmd/apply"
	kubediff "k8s.io/kubectl/pkg/cmd/diff"
	cmdutil "k8s.io/kubectl/pkg/cmd/util"
	"k8s.io/kubectl/pkg/scheme"
	utilexec "k8s.io/utils/exec"
)

const (
	maxDiffAttempts       = 4
	diffContextLines      = 3
	lastAppliedAnnotation = "kubectl.kubernetes.io/last-applied-configuration"
	diffFilePermission    = 0o600
)

type objectDiff struct {
	name      string
	live      string
	merged    string
	extraKeys []string
}

func (drift *Drift) runGoDiff(path, namespace string) (string, bool, error) {
	config := genericclioptions.NewConfigFlags(true)
	config.KubeConfig = &drift.kubeConfig
	config.Context = &drift.kubeContext
	config.Namespace = &namespace
	factory := cmdutil.NewFactory(config)

	pairs, err := drift.collectGoDiffs(path, namespace, factory)
	if err != nil {
		return "", false, err
	}

	render := renderGoDiff
	if os.Getenv("KUBECTL_EXTERNAL_DIFF") != "" {
		render = runCustomGoDiff
	}

	output, changed, err := render(pairs)
	if err != nil {
		return "", false, err
	}

	for _, pair := range pairs {
		output, changed = appendExtraKeyFindings(output, changed, pair.extraKeys)
	}

	return output, changed, nil
}

func (drift *Drift) collectGoDiffs(path, namespace string, factory cmdutil.Factory) ([]objectDiff, error) {
	result := factory.NewBuilder().
		Unstructured().
		VisitorConcurrency(max(1, drift.Concurrency)).
		NamespaceParam(namespace).DefaultNamespace().
		FilenameParam(namespace != "", &resource.FilenameOptions{Filenames: []string{path}}).
		Flatten().
		Do()

	return collectObjectDiffs(result, factory, drift.ShowSecrets)
}

func collectObjectDiffs(result resource.Visitor, factory cmdutil.Factory, showSecrets bool) ([]objectDiff, error) {
	var openAPIRoot openapi3.Root
	if client, err := factory.OpenAPIV3Client(); err == nil {
		openAPIRoot = openapi3.NewRoot(client)
	}

	var (
		pairsMu sync.Mutex
		pairs   []objectDiff
	)

	err := result.Visit(func(info *resource.Info, visitErr error) (objectErr error) {
		if visitErr != nil {
			return visitErr
		}

		defer func() {
			if objectErr != nil {
				objectErr = &ResourceError{Kind: info.Mapping.GroupVersionKind.Kind, Name: info.Name, Namespace: info.Namespace, Err: objectErr}
			}
		}()

		obj := kubediff.InfoObject{
			LocalObj:      info.Object.DeepCopyObject(),
			Info:          info,
			Encoder:       scheme.DefaultJSONEncoder(),
			OpenAPIGetter: factory,
			OpenAPIV3Root: openAPIRoot,
			FieldManager:  apply.FieldManagerClientSideApply,
			IOStreams:     genericiooptions.IOStreams{ErrOut: io.Discard},
		}

		merged, err := previewObject(&obj)
		if err != nil {
			return err
		}

		pair, err := prepareObjectDiff(obj.Name(), obj.Live(), merged, showSecrets)
		if err != nil {
			return err
		}

		pair.extraKeys, err = findExtraDataKeys(obj.LocalObj, obj.Live(), showSecrets)
		if err != nil {
			return err
		}

		pairsMu.Lock()

		pairs = append(pairs, pair)
		pairsMu.Unlock()

		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(pairs, func(left, right int) bool { return pairs[left].name < pairs[right].name })

	return pairs, nil
}

func previewObject(obj *kubediff.InfoObject) (runtime.Object, error) {
	for attempt := range maxDiffAttempts {
		if err := obj.Info.Get(); err != nil {
			if !apierrors.IsNotFound(err) {
				return nil, err
			}

			obj.Info.Object = nil
		}

		obj.Force = attempt == maxDiffAttempts-1

		merged, err := obj.Merged()
		if !apierrors.IsConflict(err) || obj.Force {
			apply.WarnIfDeleting(obj.Live(), obj.ErrOut)

			return merged, err
		}
	}

	return nil, &drifterrors.DriftError{Message: "dry-run diff exhausted conflict retries"}
}

func prepareObjectDiff(name string, live, merged runtime.Object, showSecrets bool) (objectDiff, error) {
	kind := merged.GetObjectKind().GroupVersionKind()
	if !showSecrets && kind.Group == "" && kind.Version == "v1" && kind.Kind == "Secret" {
		masker, err := kubediff.NewMasker(live, merged)
		if err != nil {
			return objectDiff{}, err
		}

		if live != nil {
			live = masker.From()
		}

		merged = masker.To()
		maskSecretApplyAnnotation(live, merged)
	}

	before, err := printDiffObject(live)
	if err != nil {
		return objectDiff{}, err
	}

	after, err := printDiffObject(merged)

	return objectDiff{name: name, live: before, merged: after}, err
}

func maskSecretApplyAnnotation(live, merged runtime.Object) {
	objects := []runtime.Object{live, merged}
	values := make([]string, len(objects))

	for index, object := range objects {
		if accessor, err := meta.Accessor(object); err == nil {
			values[index] = accessor.GetAnnotations()[lastAppliedAnnotation]
		}
	}

	for index, object := range objects {
		accessor, err := meta.Accessor(object)
		if err != nil || values[index] == "" {
			continue
		}

		annotations := accessor.GetAnnotations()

		marker := "***"
		if values[0] != "" && values[1] != "" && values[0] != values[1] {
			marker = []string{"*** (before)", "*** (after)"}[index]
		}

		annotations[lastAppliedAnnotation] = marker
		accessor.SetAnnotations(annotations)
	}
}

func printDiffObject(object runtime.Object) (string, error) {
	if object != nil {
		object = object.DeepCopyObject()
		if accessor, err := meta.Accessor(object); err == nil {
			accessor.SetManagedFields(nil)
		}
	}

	var output bytes.Buffer

	err := (&kubediff.Printer{}).Print(object, &output)

	return output.String(), err
}

func renderGoDiff(pairs []objectDiff) (string, bool, error) {
	var output strings.Builder

	for _, pair := range pairs {
		if pair.live == pair.merged {
			continue
		}

		err := difflib.WriteUnifiedDiff(&output, difflib.UnifiedDiff{
			A:        diffLines(pair.live),
			B:        diffLines(pair.merged),
			FromFile: "LIVE/" + pair.name,
			ToFile:   "MERGED/" + pair.name,
			Context:  diffContextLines,
		})
		if err != nil {
			return "", false, err
		}
	}

	return output.String(), output.Len() > 0, nil
}

func diffLines(input string) []string {
	if input == "" {
		return nil
	}

	lines := strings.SplitAfter(input, "\n")
	if lines[len(lines)-1] == "" {
		return lines[:len(lines)-1]
	}

	return lines
}

func runCustomGoDiff(pairs []objectDiff) (string, bool, error) {
	differ, err := kubediff.NewDiffer("LIVE", "MERGED")
	if err != nil {
		return "", false, err
	}
	defer differ.TearDown()

	for _, pair := range pairs {
		if filepath.Base(pair.name) != pair.name {
			return "", false, &drifterrors.DriftError{Message: fmt.Sprintf("invalid diff filename %q", pair.name)}
		}

		if err = os.WriteFile(filepath.Join(differ.From.Dir.Name, pair.name), []byte(pair.live), diffFilePermission); err != nil {
			return "", false, err
		}

		if err = os.WriteFile(filepath.Join(differ.To.Dir.Name, pair.name), []byte(pair.merged), diffFilePermission); err != nil {
			return "", false, err
		}
	}

	var output bytes.Buffer

	program := kubediff.NewDiffOptions(genericiooptions.IOStreams{Out: &output, ErrOut: &output}).Diff
	err = differ.Run(program)

	var exitErr utilexec.ExitError

	if errors.As(err, &exitErr) && exitErr.ExitStatus() == 1 {
		return output.String(), true, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("custom diff failed: %w: %s", err, output.String())
	}

	return "", false, nil
}
