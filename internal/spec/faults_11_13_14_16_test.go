package spec

// Faults 11, 13, 14 and 16. In testdata/faultNN, before.out is from before the injection, after.out is the first
// answer after it that said broken and later.out is from minutes later. The other .out files are from a run with a
// mistake planted in the injection, unless a comment says otherwise. Those runs are not linked.

import "time"

// What fault 13 prints under the message of curl when the name runs out of time and the address answers.
const exit28Name = "command terminated with exit code 28\nby name: 28\nby address: 0"

var faults11to16 = []faultWant{
	{
		id: "11",
		// witness-broken: the injection patched the other Service, so it is not web that broke.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "witness-broken": unclear},
		madeUp: []madeUp{
			{"both Services refuse", exit7 + "web: 7\n" + exit7 + "witness: 7", unclear},
			{"another exit code", "command terminated with exit code 22\nweb: 22\nwitness: 0", unclear},
			// Nothing listens, so the node refuses. No answer at all is another harm.
			{"web times out", "command terminated with exit code 28\nweb: 28\nwitness: 0", unclear},
		},
		target: []string{`{namespace="shop", service="web"}`, `{namespace="shop", endpoint="web"}`, `{namespace="shop", endpointslice=~"web-.*"}`},
	},
	{
		id: "13",
		// one-copy: CoreDNS was scaled to 1.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "one-copy": works},
		madeUp: []madeUp{
			// The name fails, but so does the address, so it may not be the name.
			{"the address fails too", "curl: (6) Could not resolve host: web\nby name: 6\n" + exit7 + "by address: 7", unclear},
			{"the name is refused", exit7 + "by name: 7\nby address: 0", unclear},
			// The second named error. The trial did not show it.
			{"the lookup times out", "curl: (28) Resolving timed out after 10000 milliseconds\n" + exit28Name, broken},
			// The same exit code, but the name was found.
			{"the connection times out", "curl: (28) Connection timed out after 10001 milliseconds\n" + exit28Name, unclear},
		},
		target: []string{`{job="coredns"}`, `{namespace="kube-system", deployment="coredns"}`,
			`{namespace="kube-system", replicaset=~"coredns-.*"}`, `{namespace="kube-system", pod=~"coredns-.*"}`,
			`{namespace="kube-system", service="kube-dns"}`, `{namespace="kube-system", endpointslice=~"kube-dns-.*"}`},
	},
	{
		id: "14",
		// two-copies: the app was scaled to 2, which fits. two-copies-soon: the second copy was not ready yet.
		// The real injection ran on the same cluster afterwards, so before.out counts two copies too.
		// untouched is from before anything was done to the app.
		real: map[string]answer{"before": works, "after": broken, "later": broken,
			"two-copies-soon": unclear, "two-copies": works, "untouched": works},
		madeUp: []madeUp{{"refused for another reason", `1 of 3 copies are missing: pods "stock-1" is forbidden: ` +
			`error looking up service account stock/default: serviceaccount "default" not found`, unclear}},
		target:       []string{`{namespace="stock", resourcequota="stock"}`},
		consequences: []string{`{namespace="stock", deployment="stock"}`, `{namespace="stock", replicaset=~"stock-.*"}`},
	},
	{
		id: "16",
		// The last good report can be 2 minutes old at the injection, and "broken" needs 5.
		check: 7 * time.Minute,
		// four-minutes is from the wait for "broken" after the real injection, not from a planted mistake.
		real: map[string]answer{"before": works, "after": broken, "later": broken,
			"four-minutes": unclear, "not-injected": works},
		madeUp: []madeUp{
			{"3 minutes", "the last report is 3 minutes old", works},
			{"two digits", "the last report is 14 minutes old", broken},
			{"never a report", `jq: error (at <unknown>): date "" does not match format "%Y-%m-%dT%H:%M:%SZ"`, unclear},
		},
		target: []string{`{namespace="shop", cronjob="report"}`},
	},
}
