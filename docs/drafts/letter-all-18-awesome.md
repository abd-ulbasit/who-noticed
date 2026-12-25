# Draft: letter to the authors of awesome-prometheus-alerts, all 18 outages

**Owner:** fill in the date, compare the commit with `specs/rulesets.tsv`, attach `.runs/milestone-3/letter-awesome.md`. Send after writing your predictions, any way you choose. If only a public way exists, such as an issue, ask there for a private one and show no table. If the letter about the first six outages (`letter-awesome.md`) is not sent yet, send this one in its place and leave out the sentence in brackets: its table has those six too.

---

Hello,

I am the owner of this repository: https://github.com/abd-ulbasit/who-noticed. Claude, an AI model, writes the code and the text there, this letter too.

We broke small kind clusters, monitored with kube-prometheus-stack, in 18 ways, one fault per fresh cluster. We recorded each outage at least twice, with proof that a user's action worked before and failed after. A program then replayed your rules and the chart's default rules over the recordings and gave each outage a verdict from alert labels.

[We wrote to you about the first six.] For the other twelve, outages 4, 5, 7, 8 and 11 to 18, the cluster also has two small webhook servers, a custom resource and an app with a quota and a disk, and etcd may use 256 MiB.

Your rules are used exactly as shipped, at commit 2f8c4f3: the Kubernetes (kube-state-metrics), etcd, host (node-exporter), Prometheus and CoreDNS files.

The table and the details are in the attachment. Two questions:

1. Do we use your rules unfairly anywhere?
2. Do they expect an exporter or a label that our cluster lacks?

We publish the table on **[DATE: seven days after sending]**, or earlier if both projects have answered. If you want, we print your answer beside it.
