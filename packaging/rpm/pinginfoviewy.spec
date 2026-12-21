# SPDX-License-Identifier: GPL-3.0-or-later
#
# Packages the program as "make rpm" built and staged it; nothing is
# compiled here. The Makefile passes pkg_version and stagedir.
#
# The Qt packages the program needs are not listed: rpmbuild works them out
# from the libraries the program was linked against, so the package fits the
# Fedora release it was built on.

# The program is built stripped, so there is nothing for a debuginfo package.
%global debug_package %{nil}
%undefine _missing_build_ids_terminate_build

Name:           pinginfoviewy
Version:        %{pkg_version}
Release:        1%{?dist}
Summary:        Ping many hosts at once and watch the results in a table
License:        GPL-3.0-or-later
URL:            https://github.com/silversword411/pinginfoviewy

%description
PingInfoViewY pings many hosts at once, by ICMP over IPv4 and IPv6 or by
TCP connection, and shows succeeded and failed counts, ping times, TTL,
host name and MAC address of every host in a table, with the ping history
of the selected host below.

It can save the table as text, CSV, HTML or XML, also from the command
line without opening a window, and play a sound or run a command when a
host fails or recovers. It reproduces the behaviour of the Windows utility
PingInfoView and reads and writes its configuration file.

%install
mkdir -p %{buildroot}
cp -a %{stagedir}/. %{buildroot}/

%files
%license %{_datadir}/licenses/%{name}/LICENSE
%{_bindir}/%{name}
%{_datadir}/applications/%{name}.desktop
%{_datadir}/icons/hicolor/scalable/apps/%{name}.svg
%{_metainfodir}/io.github.silversword411.%{name}.metainfo.xml
%{_mandir}/man1/%{name}.1*
%{_datadir}/bash-completion/completions/%{name}
%{_datadir}/zsh/site-functions/_%{name}
%{_datadir}/fish/vendor_completions.d/%{name}.fish
