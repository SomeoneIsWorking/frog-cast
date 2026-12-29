---
id: 0019
title: Pair a device with its fingerprint sensor, allowed on the host
status: in-progress
created: 2026-12-30
---

Asked for by the user 2026-12-30 (Fedora PC), after hearing that anyone on the home network can control an instance and
would be able to delete library files (issue 0018). The sensor is meant, not a key's fingerprint: the Mac and the
Android phone have one and the PC does not, so only the client confirms with a fingerprint, and the host just
allows it.

## Design

- Client: asking to pair takes a fingerprint, Touch ID on the Mac and the system's biometric prompt on Android. Only
  pairing asks for it, not each use.
- Host: shows which device asks, with Allow and Deny. The desktop app asks in its window. An instance without a window
  asks through a desktop notification on its machine; a `frog-cast` command does the same without a desktop.
- Once allowed, the client keeps a key of its own that the host knows it by. Paired devices are listed on the host
  and can be removed.
- Unpaired devices can only find an instance and ask to pair. Pairing replaces the optional token (`X-Cast-Token`).
- The media port stays open, since a Chromecast cannot pair.
- The host cannot verify that a fingerprint was really given, only that its own user pressed Allow: Allow is what keeps
  a stranger out, and the fingerprint keeps someone else holding the phone or the Mac from pairing it.
- Deleting from the library (issue 0018) comes after this, for paired devices.
