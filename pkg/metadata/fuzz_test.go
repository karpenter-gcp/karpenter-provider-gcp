/*
Copyright 2027 The Karpenter GCP Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package metadata

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// FuzzParseKubeEnv checks that kube-env survives parse -> render -> parse.
// Rendering sorts keys and drops the kubelet flags Karpenter sets itself, so the
// parsed fields are compared rather than the original text.
func FuzzParseKubeEnv(f *testing.F) {
	valid := strings.Join([]string{
		"ZONE: us-central1-a",
		"MULTILINE: first line",
		"  second line",
		`RENDERED_INSTALLABLES: {"component":{"containerArgs":["bash","-uexc","exit 0\n"]}}`,
		"KUBELET_ARGS: --v=2 --max-pods=110 --node-labels=a=b --register-with-taints=a=b:NoSchedule --feature-gates=GracefulNodeShutdown=true,NodeSwap=true",
		"  --cloud-provider=external",
		"CLUSTER_NAME: demo",
		"",
	}, "\n")

	f.Add(valid)
	f.Add("")
	f.Add(valid[:len(valid)/2])
	f.Add(strings.ReplaceAll(valid, ": ", ":"))
	f.Add(strings.ReplaceAll(valid, "\n", "\r\n"))
	f.Add("no key yet\nZONE: a\nhello\n\nZONE: b")
	f.Add("KUBELET_ARGS: \nZONE: a")
	f.Add("KUBELET_ARGS: --max-pods=110")
	f.Add("KUBELET_ARGS: --feature-gates GracefulNodeShutdown=true --feature-gates")
	f.Add("KEY: \xff\x00")

	f.Fuzz(func(t *testing.T, raw string) {
		env := parseKubeEnv(raw)

		// A value is kept verbatim and runs up to the next key or the end of the input.
		// The last one wins when a key is repeated.
		text := "\n" + raw + "\n"
		for key, value := range env.entries {
			entry := "\n" + key + ": " + value + "\n"
			start := strings.LastIndex(text, entry)
			require.NotEqual(t, -1, start, "entry %q is not in the input", entry)
			if rest := text[start+len(entry):]; rest != "" {
				next, _, _ := strings.Cut(rest, "\n")
				_, _, isKey := splitKubeEnvEntry(next)
				require.True(t, isKey, "line %q was lost from %q", next, key)
			}
		}

		// Karpenter sets these itself, so nothing may leak in from the source template.
		require.Empty(t, env.kubeletArgs.nodeLabels)
		require.Empty(t, env.kubeletArgs.nodeTaints)
		require.Nil(t, env.kubeletArgs.maxPods)
		for _, arg := range env.kubeletArgs.other {
			for _, flag := range []string{"--max-pods=", "--node-labels=", "--register-with-taints="} {
				require.False(t, strings.HasPrefix(arg, flag), "source flag %q was kept", arg)
			}
		}

		rendered := env.String()
		again := parseKubeEnv(rendered)
		require.Equal(t, env.entries, again.entries)
		require.Equal(t, env.kubeletArgs.other, again.kubeletArgs.other)
		require.Equal(t, rendered, again.String())
	})
}
