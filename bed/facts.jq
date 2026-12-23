# Turn a list of rules into the lines of facts.txt.
[.[] | select(.type == "alerting")] as $alerts
| . as $all
| "alert rules: \($alerts | length)",
  "different names: \($alerts | map(.name) | unique | length)",
  ($alerts | group_by(.severity)[] | "severity \(.[0].severity): \(length)"),
  ($alerts | group_by(.seconds)[] | "waiting time \(.[0].seconds / 60) min: \(length)"),
  # A family is every metric whose name starts with "<family>_". Recording rules count as readers too.
  (("kube_service", "kube_endpointslice", "kube_endpoint", "kube_namespace",
    "apiserver_admission_webhook", "kube_cronjob") as $family
   | [$all[] | select(.expr | test("(^|[^a-zA-Z0-9_:])" + $family + "_"))]
   | "rules that read \($family)_*: \(length)")
