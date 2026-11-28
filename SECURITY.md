# Security

Security is one of Decibel's core values, so reports are very welcome.

## Reporting a problem
Please report security problems **privately** through GitHub: open the
[Security tab of this repository](https://github.com/safetymax/decibel/security) and choose
**Report a vulnerability**. Please don't open a public issue for them.

Helpful to include: what you found, how to reproduce it, which version (desktop app and/or server),
and what an attacker could do with it. You'll get an answer, and a fix ships as a normal update
(desktop apps and servers update themselves).

## What counts
- Anything that lets someone read or change what they shouldn't: other people's DMs (end-to-end
  encrypted), another server's data, accounts or keys on someone's device.
- Ways around a server's fingerprint check, message or profile signatures, or the sandbox that app
  channels run in.
- A server or member making someone else's Decibel app run code, open files or reach the network.
- Ways to crash or lock up a server from the outside.

Not a vulnerability: a host reading their own server's channels (hosts can, by design; only DMs are
end-to-end encrypted), and limits that a host sets on purpose.

## Past reviews
The [security review](docs/security/2026-11-27-review.html) and the
[testing round](docs/security/2026-11-27-testing.html) list what was checked and fixed.
