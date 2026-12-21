// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !linux && !darwin && !windows

package arp

func table() map[string]string { return nil }
