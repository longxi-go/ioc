// Copyright © 2026-present the longxi-go/ioc authors. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package compiler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/longxi-go/gosr/tools/pkg/annotation/generate"
)

func TestThirdPartyContractRequiresExplicitProxyPolicy(t *testing.T) {
	for _, test := range []struct {
		policy, want string
	}{
		{
			"// no proxy declaration",
			":raw",
		},
		{
			"// +at:aop:Proxy:enabled=false",
			":raw",
		},
		{
			"// +at:aop:Proxy:metadata=interface",
			"advised:raw",
		},
	} {
		dir := fixture(t, strings.Replace(fixtureSource(t, "aop/third-party/main.go.tmpl"), "// PROXY_POLICY", test.policy, 1))
		if _, err := Run(context.Background(), Options{
			Dir: dir,
		}); err != nil {
			t.Fatal(err)
		}
		command := exec.Command("go", "run", ".")
		command.Dir = dir
		output, err := command.CombinedOutput()
		if err != nil || strings.TrimSpace(string(output)) != test.want {
			t.Fatalf("proxy policy %s: %v\n%s", test.policy, err, output)
		}
	}
}

func TestRejectedReplayRetainsLastCompletePartialTuple(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/replay-rejected/main.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "42/x 1 <nil>" {
		t.Fatalf("rejected replay: %v\n%s", err, output)
	}
}

func TestCommonAndObservationOnlyAspectLibraryPublishes(t *testing.T) {
	dir, _ := libraryFixture(t)
	write(t, filepath.Join(dir, "main.go"), fixtureSource(t, "aop/library/common.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir:     dir,
		Library: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCommonAroundWaitsForAdmittedProceedBeforeCopyingTuple(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/common-async/main.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", "-race", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "partial:42 true" {
		t.Fatalf("admitted concurrent completion: %v\n%s", err, output)
	}
}

func TestThirdPartyPointerAliasCannotEnableAutomaticProxy(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/third-party-alias/main.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("third-party alias: %v\n%s", err, output)
	}
}

func TestApplicationAspectComposesPublishedTargetWithoutDoubleWrapping(t *testing.T) {
	library, path := libraryFixture(t)
	write(t, filepath.Join(library, "main.go"), fixtureSource(t, "aop/library/aspect.go.tmpl"))
	write(t, filepath.Join(library, "target.go"), fixtureSource(t, "aop/library/target.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir:     library,
		Library: true,
	}); err != nil {
		t.Fatal(err)
	}
	before := string(mustRead(t, filepath.Join(library, generatedFileName)))
	dir := fixture(t, fixtureSource(t, "aop/library/consumer.go.tmpl"))
	write(t, filepath.Join(dir, "go.mod"), string(mustRead(t, filepath.Join(dir, "go.mod")))+"require "+path+" v1.2.3\nreplace "+path+" => "+library+"\n")
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "application:library:42 <nil>" {
		t.Fatalf("cross-module target: %v\n%s", err, output)
	}
	if after := string(mustRead(t, filepath.Join(library, generatedFileName))); after != before {
		t.Fatal("consumer modified owner publication")
	}
}

func TestGeneratedObservationUsesOneFrameworkControlledChainPosition(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/observation/main.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "partial:42 true\npartial:blocked true 2" {
		t.Fatalf("observation chain: %v\n%s", err, output)
	}
}

func TestPublishedAspectOwnerBridgeAppliesWithoutWritingDependency(t *testing.T) {
	library, path := libraryFixture(t)
	write(t, filepath.Join(library, "main.go"), fixtureSource(t, "aop/library/aspect.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir:     library,
		Library: true,
	}); err != nil {
		t.Fatal(err)
	}
	before := string(mustRead(t, filepath.Join(library, generatedFileName)))
	dir := fixture(t, fixtureSource(t, "aop/library/main.go.tmpl"))
	write(t, filepath.Join(dir, "go.mod"), string(mustRead(t, filepath.Join(dir, "go.mod")))+"require "+path+" v1.2.3\nreplace "+path+" => "+library+"\n")
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "library:42 <nil>" {
		t.Fatalf("published owner bridge: %v\n%s", err, output)
	}
	if after := string(mustRead(t, filepath.Join(library, generatedFileName))); after != before {
		t.Fatal("consumer modified dependency adapter")
	}
}

func TestGeneratedReplayReentersTypedDownstreamWithCompleteTuple(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/replay/main.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "42/x 3 <nil>" {
		t.Fatalf("replay lost tuple or attempts: %v\n%s", err, output)
	}
}

func TestAOPFactoryMetadataRequiresExplicitAssociation(t *testing.T) {
	source := fixtureSource(t, "aop/typed/main.go.tmpl")
	source = strings.Replace(source, "// +at:ioc:Component\n// +at:ioc:Expose=Orders\ntype Memory struct{}", "// +at:ioc:Bean\nfunc NewOrders() Orders { return &Memory{} }\n\ntype Memory struct{}", 1)
	dir := fixture(t, source)
	_, err := Run(context.Background(), Options{
		Dir: dir,
	})
	if err == nil || !strings.Contains(err.Error(), "implementation association") {
		t.Fatalf("opaque factory silently used interface metadata: %v", err)
	}
}

func TestAOPFactorySelectsDeclaredImplementationMetadata(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/implementations/main.go.tmpl"))
	if _, err := generate.Run(context.Background(), generate.Options{
		Dir:   dir,
		Roots: []string{"."},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	for _, implementation := range []string{"memory", "remote"} {
		command := exec.Command("go", "run", ".")
		command.Dir = dir
		command.Env = append(os.Environ(), "AOP_IMPLEMENTATION="+implementation)
		output, err := command.CombinedOutput()
		if err != nil || strings.TrimSpace(string(output)) != implementation+":42 <nil>" {
			t.Fatalf("implementation %s: %v\n%s", implementation, err, output)
		}
	}
}

func TestAOPValidatesUnmatchedAdviceAndUnregisteredDeclarations(t *testing.T) {
	for _, test := range []struct {
		scenario, want string
	}{
		{
			"unused-cycle",
			"cyclic reference",
		},
		{
			"invalid-advice",
			"interceptor method",
		},
	} {
		t.Run(test.scenario, func(t *testing.T) {
			dir := fixture(t, fixtureSource(t, "aop/"+test.scenario+"/main.go.tmpl"))
			_, err := Run(context.Background(), Options{
				Dir: dir,
			})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("wanted %q, got %v", test.want, err)
			}
		})
	}
}

func TestGeneratedAOPRetainsTypedVariadicTupleAndOwner(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/typed/main.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "audit:42+default/x/audit 2 <nil>" {
		t.Fatalf("generated typed advice was not executed: %v\n%s", err, output)
	}
	if _, err := Run(context.Background(), Options{
		Dir:   dir,
		Check: true,
	}); err != nil {
		t.Fatal("freshly generated AOP output is stale", err)
	}
}

func TestGeneratedFunctionInterceptorHandlesDifferentBusinessSignatures(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/function-interceptor/main.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	generated := string(mustRead(t, filepath.Join(dir, generatedFileName)))
	if strings.Contains(generated, "ProceedingJoinPoint") || !strings.Contains(generated, "AssembleMethod") {
		t.Fatalf("generated proxy does not use the common interceptor contract:\n%s", generated)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	want := "audit:42+ <nil>\n8 <nil>\n<nil>"
	if err != nil || strings.TrimSpace(string(output)) != want {
		t.Fatalf("common FunctionInterceptor dispatch: %v\nwant: %s\ngot: %s", err, want, output)
	}
}

func TestGeneratedProxyConvertsImportedTypedValueOrigin(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/value-origin-proxy/main.go.tmpl"))
	adapter := filepath.Join(dir, "adapter")
	write(t, filepath.Join(adapter, "go.mod"), fixtureSource(t, "aop/value-origin-proxy/adapter/go.mod"))
	write(t, filepath.Join(adapter, "bridge", "bridge.go"), fixtureSource(t, "aop/value-origin-proxy/adapter/bridge/bridge.go.tmpl"))
	write(t, filepath.Join(adapter, "support", "support.go"), fixtureSource(t, "aop/value-origin-proxy/adapter/support/support.go.tmpl"))
	write(t, filepath.Join(adapter, "global", "global.go"), fixtureSource(t, "aop/value-origin-proxy/adapter/global/global.go.tmpl"))
	modulePath := filepath.Join(dir, "go.mod")
	moduleFile := string(mustRead(t, modulePath))
	moduleFile += "\nrequire example.org/value-origin-adapter v0.0.0\n"
	moduleFile += "replace example.org/value-origin-adapter => " + adapter + "\n"
	write(t, modulePath, moduleFile)

	loaded, err := loadAOPSourcePackages(context.Background(), packageLoad{
		Dir:      dir,
		Patterns: []string{"./..."},
	})
	if err != nil {
		t.Fatal(err)
	}
	bridge := packageByPath(t, loaded, "example.org/value-origin-adapter/bridge")
	if len(bridge.Syntax) == 0 {
		t.Fatal("imported Value helper package source was not selected")
	}
	for _, path := range []string{
		"example.org/value-origin-adapter/support",
		"example.org/value-origin-adapter/global",
	} {
		if len(packageByPath(t, loaded, path).Syntax) == 0 {
			t.Fatalf("nested Value source package %s was not selected", path)
		}
	}
	origins, err := aopValueOrigins(loaded)
	if err != nil {
		t.Fatal(err)
	}
	application := packageByPath(t, loaded, "example.org/app")
	readCloser := application.Imports["io"].Types.Scope().Lookup("ReadCloser").Type()
	if !containsOrigin(origins, readCloser) {
		t.Fatalf("imported ValueOf origin not tracked: %v", origins)
	}

	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	generated := string(mustRead(t, filepath.Join(dir, generatedFileName)))
	if !strings.Contains(generated, "gosraop.ValueAs[") ||
		!strings.Contains(generated, "ReadCloser](businessArguments[0].Value())") {
		t.Fatalf("generated bridge omitted the imported ValueOf source type:\n%s", generated)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "true <nil>" {
		t.Fatalf("imported typed nil assignment: %v\n%s", err, output)
	}
}

func TestGeneratedAOPOwnerBridgePreservesPrivateAdviceAndFunctionTypes(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/cross-package/main.go.tmpl"))
	for _, path := range []string{"contracts/contracts", "business/business", "aspects/aspect"} {
		write(t, filepath.Join(dir, path+".go"), fixtureSource(t, "aop/cross-package/"+path+".go.tmpl"))
	}
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "audit:42 <nil>" {
		t.Fatalf("owner-local advice bridge failed: %v\n%s", err, output)
	}
}

func TestAOPRejectsMissingRolesAndConflictingEffectiveMetadata(t *testing.T) {
	for _, test := range []struct {
		name, source, want string
	}{
		{
			"receiver-role",
			strings.Replace(fixtureSource(t, "aop/typed/main.go.tmpl"), "// +at:aop:Aspect:group=audit\n", "", 1),
			"Aspect receiver",
		},
		{
			"selector-reference",
			strings.Replace(fixtureSource(t, "aop/typed/main.go.tmpl"), "value=\"reads()\"", "value=\"missing()\"", 1),
			"unknown reference",
		},
		{
			"metadata-conflict",
			strings.Replace(fixtureSource(t, "aop/metadata/main.go.tmpl"), "// +at:custom:self.Audited=\"order\"\nfunc", "// +at:custom:self.Audited=\"other\"\nfunc", 1),
			"conflicting effective annotation",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := fixture(t, test.source)
			if test.name == "metadata-conflict" {
				if _, err := generate.Run(context.Background(), generate.Options{
					Dir:   dir,
					Roots: []string{"."},
				}); err != nil {
					t.Fatal(err)
				}
			}
			_, err := Run(context.Background(), Options{
				Dir: dir,
			})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("wanted %q, got %v", test.want, err)
			}
		})
	}
}

func TestGeneratedAOPMaterializesEffectiveMethodAnnotations(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/metadata/main.go.tmpl"))
	if _, err := generate.Run(context.Background(), generate.Options{
		Dir:   dir,
		Roots: []string{"."},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "order:42 <nil>" {
		t.Fatalf("effective annotation or selection lost: %v\n%s", err, output)
	}
	if _, err := Run(context.Background(), Options{
		Dir:   dir,
		Check: true,
	}); err != nil {
		t.Fatalf("effective annotation provenance changed in an isolated source copy: %v", err)
	}
}

func TestGeneratedCommonAroundRetainsPartialResultsAndCanReject(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "aop/common/main.go.tmpl"))
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "partial:42 true\ntrue true" {
		t.Fatalf("common Around lost the typed return tuple or rejection: %v\n%s", err, output)
	}
}

func TestContextFreeScopedProxyIsRejectedDuringGeneration(t *testing.T) {
	for _, declaration := range []string{"Memory", "Authentication"} {
		t.Run(declaration, func(t *testing.T) {
			source := fixtureSource(t, "aop/observation/main.go.tmpl")
			source = strings.ReplaceAll(source, "Get(context.Context, string)", "Get(string)")
			source = strings.ReplaceAll(source, "Get(_ context.Context, id string)", "Get(id string)")
			source = strings.ReplaceAll(source, "orders.Get(ctx,", "orders.Get(")
			source = strings.Replace(source, "type "+declaration+" struct{}", "// +at:ioc:Scope=request\ntype "+declaration+" struct{}", 1)
			dir := fixture(t, source)
			_, err := Run(context.Background(), Options{
				Dir: dir,
			})
			if err == nil || !strings.Contains(err.Error(), "requires a leading context.Context") {
				t.Fatalf("context-free request dependency needs a generation diagnostic: %v", err)
			}
		})
	}
}

func TestNestedModuleTargetRequiresExplicitProxyPolicy(t *testing.T) {
	source := strings.ReplaceAll(fixtureSource(t, "aop/third-party-alias/main.go.tmpl"), "\"bytes\"", "\"example.org/app/sdk\"")
	source = strings.ReplaceAll(source, "bytes.Buffer", "sdk.Writer")
	dir := fixture(t, source)
	sdk := t.TempDir()
	write(t, filepath.Join(sdk, "go.mod"), "module example.org/app/sdk\n\ngo 1.27.0\n")
	write(t, filepath.Join(sdk, "writer.go"), fixtureSource(t, "aop/nested-module/writer.go.tmpl"))
	write(t, filepath.Join(dir, "go.mod"), string(mustRead(t, filepath.Join(dir, "go.mod")))+"\nrequire example.org/app/sdk v0.0.0\nreplace example.org/app/sdk => "+sdk+"\n")
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("nested module: %v\n%s", err, output)
	}
}

func TestObservationRejectsIncompatibleExitContract(t *testing.T) {
	for _, replacement := range []string{
		"type ObservationExit aop.ObservationExitFunc",
		"type ObservationExit = func(string)",
	} {
		t.Run(replacement, func(t *testing.T) {
			source := strings.Replace(fixtureSource(t, "aop/observation-invalid/main.go.tmpl"),
				"type ObservationExit aop.ObservationExitFunc", replacement, 1)
			dir := fixture(t, source)
			_, err := Run(context.Background(), Options{
				Dir: dir,
			})
			if err == nil || !strings.Contains(err.Error(), "observation signature") {
				t.Fatalf("invalid exit contract was not diagnosed: %v", err)
			}
		})
	}
}
