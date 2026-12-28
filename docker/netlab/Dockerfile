# Where the network tests run: the packages of the distribution the firewall is made for.
FROM debian:13-slim
RUN apt-get update && apt-get install -y --no-install-recommends conntrack dbus dnsmasq-base iproute2 iputils-ping nftables openssl openvpn procps python3 charon-systemd strongswan-swanctl systemd && rm -rf /var/lib/apt/lists/*
