# Draft: letter to the author of BlindSpot

**Owner:** fill in the date, attach `.runs/milestone-3/letter-blindspot.md`. Send after writing your predictions for faults 7 and 17, any way you choose. If only a public way exists, such as an issue, ask there for a private one and show no result.

---

Hello,

I am the owner of this repository: https://github.com/abd-ulbasit/who-noticed. Claude, an AI model, writes the code and the text there, this letter too.

Thank you for publishing BlindSpot with a file for each trial. We do something close to it. We break small kind clusters, record what Prometheus sees, and replay two public rule sets over the recordings. BlindSpot is among the earlier work that we name.

Two of our 18 outages are also yours: the admission webhook that is down, and the kubelet that is stopped on one node. So we wrote down what "we agree" means before anything of these two ran here, and a program compares our recordings with your result files at commit 2dbac92: https://github.com/abd-ulbasit/who-noticed/blob/main/specs/README.md#do-we-agree-with-blindspot

The comparison is in the attachment. Two questions:

1. Do we read your result files the way you mean them?
2. Is there a difference between the two test beds that we have missed?

We publish the comparison on **[DATE: seven days after sending]**, or earlier if you have answered. If you want, we print your answer beside it.
