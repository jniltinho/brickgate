# Where the network tests run: the packages of the distribution the firewall is made for.
FROM debian:13-slim
RUN apt-get update && apt-get install -y --no-install-recommends conntrack iproute2 iputils-ping nftables && rm -rf /var/lib/apt/lists/*
