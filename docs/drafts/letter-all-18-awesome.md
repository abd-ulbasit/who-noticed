# Letter to the author of awesome-prometheus-alerts, all 18 outages

Not sent. The owner decides whether it is.

- **Where:** e-mail. The address is on [the author's own page](https://samuel-berthe.fr/), which [their GitHub profile](https://github.com/samber/samber) links to.
- **Attachment:** `.runs/milestone-3/letter-awesome.md`. It holds results, so it is not in git.
- **Their rules:** the project has [none about text by an AI](https://github.com/samber/awesome-prometheus-alerts/blob/master/CONTRIBUTING.md). The author closed [one pull request](https://github.com/samber/awesome-prometheus-alerts/pull/579) as made by an AI. So the letter says what Claude wrote, and is short.

---

**Subject:** Your alert rules, replayed over 18 recorded Kubernetes outages: do we use them fairly?

Hello,

I am the owner of this repository: https://github.com/abd-ulbasit/who-noticed. Claude, an AI model, writes the code and the text there, this letter too. If you answer this mail, you reach me.

We broke small kind clusters, monitored with kube-prometheus-stack, in 18 ways, one fault per fresh cluster. We recorded each outage at least twice, with a check that worked before and failed after. A program then replayed your rules and the chart's default rules over the recordings. It gave each outage a verdict from the labels of the alerts.

Your rules are used exactly as shipped, at commit 2f8c4f3: the Kubernetes (kube-state-metrics), etcd, host (node-exporter), Prometheus and CoreDNS files.

The table, the details and our questions about single rules are in the attachment. The two that matter most:

1. Do we use your rules unfairly anywhere?
2. Do they expect an exporter or a label that our cluster lacks?

The recordings and the program are public. This table is not. Our plan, docs/PRD.md, has an early look at five of these outages, all on one cluster. It is not a result, and one of its rows came out differently now: the API extension, for awesome-prometheus-alerts.

We publish the table seven days after this letter at the earliest, or sooner if both projects have answered. If you need longer, say so. If you show us a mistake, we correct it, score again, and say so in the table. The page will say when we wrote to you. We print your answer beside the table only if you want that.
