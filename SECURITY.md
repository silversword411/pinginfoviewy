# Security policy

## Reporting a vulnerability

Please do not open a public issue for a security problem. Use GitHub's
private reporting instead: on the repository page choose
**Security > Report a vulnerability**.

Include the version (`pinginfoviewy --version`), your operating system and
the steps to reproduce. You should get a reply within a week.

## Scope notes

- The program runs shell commands that you configure (failure and
  recovery commands, custom menu entries). Values taken from the network
  or the host list, such as host names and descriptions, are shell-quoted
  before they are placed into those commands. A way to break out of that
  quoting is a vulnerability. On Windows, values are quoted as program
  arguments and no shell is involved; if you start `cmd /c` yourself in a
  command, characters such as `&` in a value are interpreted by `cmd.exe`,
  so avoid passing network-supplied values such as `%HostName%` that way.
- The program needs no elevated privileges on systems that allow
  unprivileged ICMP sockets. Do not run it as root.
