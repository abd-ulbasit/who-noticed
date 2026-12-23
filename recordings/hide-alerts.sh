#!/usr/bin/env bash
# Pass stdin on, without the names of alerts. The bed's health check prints them while the recorder
# waits for a healthy bed, and the logs of the record workflow are public.
# -u: each line at once, so that a run can be followed.
exec sed -uE 's/alert (pending|firing): [A-Za-z0-9_]+/alert \1: (name hidden)/g'
