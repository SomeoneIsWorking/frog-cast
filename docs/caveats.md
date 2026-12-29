# Caveats

- 2026-12-30: the remote API is plain HTTP, so a paired device's key can be read by someone who can listen in on the
  network, or taken by a machine that poses under the instance's name. Pairing keeps out other devices, not an attacker
  on the network. TLS with the instance's certificate remembered at pairing would lift it.
