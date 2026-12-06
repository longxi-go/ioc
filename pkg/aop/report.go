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

package aop

import (
	"log/slog"

	contract "github.com/longxi-go/gosr/pkg/aop"
)

const (
	additionalFailureMessage = "AOP callback failed during invocation unwind"
	phaseAttribute           = "phase"
	failureAttribute         = "failure"
)

// DiagnosticReporter is an optional owner capability. Reporting remains outside
// business event delivery and the advice chain to avoid recursive failures.
type DiagnosticReporter interface {
	Report(contract.Diagnostic)
}

// ReportDiagnostic is the default isolated diagnostic sink used by container
// hosts. Invocation control isolates sink panic from the original result.
func ReportDiagnostic(diagnostic contract.Diagnostic) {
	slog.Error(additionalFailureMessage, phaseAttribute, diagnostic.Phase, failureAttribute, diagnostic.Failure)
}
