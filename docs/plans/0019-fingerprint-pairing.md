---
id: 0019
title: Pair devices by fingerprint before they may control an instance
status: planned
created: 2026-12-30
---

Proposed by the user 2026-12-30 (Fedora PC), after hearing that anyone on the home network can control an instance and
would be able to delete library files (issue 0018): add pairing by fingerprint.

## Design (to be confirmed by the user)

- Every install, instance, desktop and phone, makes its own key and self-signed certificate once and keeps it. The
  certificate's SHA-256 is the device's fingerprint.
- The remote API moves to TLS with certificates on both sides. Each side accepts only fingerprints it has paired.
- Pairing: the new device asks, both sides show the same short code made from the two fingerprints, and the
  instance's side accepts. After that the devices know each other for good, with nothing to type.
- An instance without a window is accepted from a device already paired with it, or on its own machine with a
  `frog-cast` command, which also covers the first device.
- Unpaired devices can only find an instance and ask to pair. Paired devices are listed and can be removed.
- It replaces the optional token (`X-Cast-Token`).
- The media port stays open, since a Chromecast cannot pair.
- Deleting from the library (issue 0018) comes after this, for paired devices.
