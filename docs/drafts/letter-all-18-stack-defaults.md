# Letter to the maintainers of kube-prometheus-stack, all 18 outages

Not sent. The owner decides whether it is.

- **Where:** one e-mail to all maintainers that [MAINTAINERS.md](https://github.com/prometheus-community/helm-charts/blob/main/MAINTAINERS.md) lists under `kube-prometheus-stack`, with their addresses.
- **Attachment:** `.runs/milestone-3/letter-stack-defaults.md`. It holds results, so it is not in git.
- **Their rules:** an AI should [say that it is one](https://github.com/prometheus-community/helm-charts/blob/main/.github/PULL_REQUEST_TEMPLATE.md). The Prometheus project [asks for disclosure](https://prometheus.io/docs/guides/contributing/), and prefers to talk with humans about issues and pull requests. So the letter says what Claude wrote, and the owner answers what comes back. Prometheus also asks [not to write to single members for support](https://prometheus.io/community/). This is not a question for support.
- **Not to kubernetes-mixin:** only the chart's Kubernetes rules come from there, and the table is about all of the chart's defaults. A change to a rule would go later to where that rule comes from, as [the chart asks](https://github.com/prometheus-community/helm-charts/blob/main/charts/kube-prometheus-stack/hack/README.md): for a Kubernetes rule to kubernetes-mixin, for an etcd rule to etcd.

---

**Subject:** The default alerts of kube-prometheus-stack, replayed over 18 recorded outages: do we use them fairly?

Hello,

I am the owner of this repository: https://github.com/abd-ulbasit/who-noticed. Claude, an AI model, writes the code and the text there, this letter too. If you answer this mail, you reach me.

We broke small kind clusters, running your chart, in 18 ways, one fault per fresh cluster. We recorded each outage at least twice, with proof that a user's action worked before and failed after. A program then replayed your default rules and awesome-prometheus-alerts over the recordings. It gave each outage a verdict from the labels of the alerts.

Your rules are used exactly as shipped in chart version 96.9.4. We know that the chart takes its Kubernetes rules, through kube-prometheus, from kubernetes-mixin: https://github.com/kubernetes-sigs/kubernetes-mixin

The table, the details and our questions about single rules are in the attachment. The two that matter most:

1. Do we use your rules unfairly anywhere?
2. Do they expect an exporter or a label that our cluster lacks?

The recordings are public already. So is an early look at five of these faults, from one shared cluster (in docs/PRD.md, under "Why it is worth doing"). Our table is not. We publish it seven days after this letter, or earlier if both projects have answered. If you want, we print your answer beside it.
