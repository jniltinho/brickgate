# Where the network tests run: the packages of the distribution the firewall is made for.
FROM debian:13-slim
RUN apt-get update && apt-get install -y --no-install-recommends bind9-host chrony conntrack dbus dns-root-data dnsmasq-base iproute2 iputils-ping kea-dhcp4-server nftables openssl openvpn procps python3 charon-systemd strongswan-swanctl systemd tcpdump udhcpc unbound wireguard-tools && rm -rf /var/lib/apt/lists/*
