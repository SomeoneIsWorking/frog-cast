---
id: 0008
title: Sleep inhibitor Refresh kills its helper at once and can dereference nil
status: open
symptom: pkg/inhibitor Refresh ends the helper it just started; a failed start leaves a nil process that Refresh dereferences
state_items: [S018]
tags: [inhibitor]
created: 2026-11-24
updated: 2026-12-09
---

Found reading `pkg/inhibitor` on 2026-11-24, not reproduced in the product yet. Next: reproduce by
starting a cast on the service and checking whether the machine's sleep inhibit holds.
