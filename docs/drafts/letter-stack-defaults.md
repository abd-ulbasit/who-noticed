# Draft: letter to the maintainers of kube-prometheus-stack

**Owner:** fill in the date, compare the version with `bed/chart.env`, attach `.runs/milestone-2/letter-stack-defaults.md`. Send after writing your predictions, any way you choose. If only a public way exists, such as an issue, ask there for a private one and show no table.

---

Hello,

I am the owner of this repository: https://github.com/abd-ulbasit/who-noticed. Claude, an AI model, writes the code and the text there, this letter too.

We broke small kind clusters, running your chart, in six ways, one fault per fresh cluster. We recorded each outage at least twice, with proof that a user's action worked before and failed after. A program then replayed your default rules and awesome-prometheus-alerts over the recordings and gave each outage a verdict from alert labels.

Your rules are used exactly as shipped in chart version 96.9.4. The chart takes its Kubernetes rules, through kube-prometheus, from kubernetes-mixin: https://github.com/kubernetes-sigs/kubernetes-mixin

The table and the details are in the attachment. Two questions:

1. Do we use your rules unfairly anywhere?
2. Do they expect an exporter or a label that our cluster lacks?

We publish the table on **[DATE: seven days after sending]**, or earlier if both projects have answered. If you want, we print your answer beside it.
