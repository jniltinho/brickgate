# An invented backup in the form of UTM 9: perl make.pl, in this directory. Nothing in it is of a real firewall.
# The word MARKER is in every place for something secret: the tests look for it after the import.
use strict; use warnings; use Storable qw(freeze);
my %o;
sub obj { my ($ref, $kind, %d) = @_; my ($c, $t) = split m{/}, $kind; my $h = delete $d{_hidden} || 0;
	$o{"REF_$ref"} = { ref => "REF_$ref", class => $c, type => $t, hidden => $h, lock => '', nodel => '', autoname => 0, data => { comment => '', %d } }; "REF_$ref" }
sub host { my ($r, $n, $a, %d) = @_; obj($r, 'network/host', name => $n, address => $a, address6 => '', interface => '', resolved => 1, resolved6 => 0, duids => [], macs => [], hostnames => [], reverse_dns => 0, %d) }
sub net { my ($r, $n, $a, $m, %d) = @_; obj($r, 'network/network', name => $n, address => $a, netmask => $m, address6 => '', netmask6 => 64, interface => '', resolved => 1, resolved6 => 0, %d) }
sub grp { my ($r, $n, @m) = @_; obj($r, 'network/group', name => $n, members => [@m], types => []) }
sub svc { my ($r, $k, $n, $l, $h) = @_; obj($r, "service/$k", name => $n, src_low => 1, src_high => 65535, dst_low => $l, dst_high => $h || $l, auto_pf_svc_dst => '', auto_pf_svc_src => '') }
sub card { my ($r, $n, $a, $m, $gw, %d) = @_;
	my @own = map { obj("$r$_->[0]", "network/interface_$_->[1]", name => "$n ($_->[2])", address => $a, resolved => 1) } ['A', 'address', 'Address'], ['N', 'network', 'Network'], ['B', 'broadcast', 'Broadcast'];
	my $p = obj("${r}P", 'itfparams/primary', name => $n, type => 'static', address => $a, netmask => $m, type6 => 'static', address6 => '::', netmask6 => 64, default_gateway_status => $gw ? 1 : 0,
		default_gateway_address => $gw || '0.0.0.0', default_gateway_status6 => 0, default_gateway_address6 => '', interface_address => $own[0], interface_network => $own[1], interface_broadcast => $own[2], resolved => 1, pd_address6 => '', pd_netmask6 => 64);
	obj($r, 'interface/' . ($d{vlantag} ? 'vlan' : 'ethernet'), name => $n, status => 1, link => 1, mtu => 1500, bandwidth => 0, proxyarp => 0, primary_address => $p, additional_addresses => [], %d) }
sub rule { my ($r, $act, $s, $v, $d, %d) = @_; obj($r, 'packetfilter/packetfilter', name => $r, action => $act, sources => $s, services => $v, destinations => $d, status => 1, log => 0, group => '', time => '',
	source_mac_addresses => '', interface => '', direction => '', auto => 0, auto_type => '', %d) }

my $any = obj('NetworkAny', 'network/any', name => 'Any', address => '0.0.0.0', address6 => '::', netmask => 0, netmask6 => 0, interface => '');
my $anysvc = obj('ServiceAny', 'service/any', name => 'Any');
my @hw = map { obj("Hw$_", 'itfhw/ethernet', name => "eth$_", hardware => "eth$_", description => 'Invented card', mac => "02:00:00:00:00:0$_") } 0, 1;
my $second = obj('Second', 'itfparams/secondary', name => 'Shop', id => 'abc', ha_node => 0, type => 'static', type6 => 'static', status => 1, address => '192.0.2.3', netmask => 24, address6 => '', netmask6 => 0, interface_address => obj('SecondA', 'network/interface_address', name => 'External [Shop] (Address)', address => '192.0.2.3'));
my $ext = card('Ext', 'External', '192.0.2.2', 24, '192.0.2.1', itfhw => $hw[1], additional_addresses => [$second]);
my $int = card('Int', 'Internal', '10.0.0.1', 24, '', itfhw => $hw[0]);
my $lab = card('Lab', 'Lab', '10.0.7.1', 24, '', itfhw => $hw[0], vlantag => 7);

my $pc = host('Pc', 'PC', '10.0.0.10', comment => "Desk 1\nground floor");
my $bound = host('Bound', 'Bound server', '10.0.0.20', interface => $int);
my $six = host('Six', 'Six', '198.51.100.7', address6 => '2001:db8::7');
my $self = host('Self', 'This firewall', '10.0.0.1');
my $branch = net('Branch', 'Branch', '172.16.4.0', 22);
my $router = host('Router', 'Router', '10.0.0.254');
my $case1 = host('Case1', 'Printer', '10.0.0.31');
my $case2 = host('Case2', 'PRINTER', '10.0.0.32');
my $range = obj('Range', 'network/range', name => 'Phones', from => '10.0.0.100', to => '10.0.0.120', from6 => '', to6 => '', interface => '');
my $dns = obj('Dns', 'network/dns_host', name => 'Update', hostname => 'update.example.com', address => '0.0.0.0', address6 => '::', interface => '', timeout => 60, resolved => 0);
my $pool = obj('Pool', 'network/availability_group', name => 'Web pool', members => [$pc], check_type => 'tcp', interface => '');
my $empty = grp('Empty', 'Nobody');
my $office = grp('Office', 'Office', $pc, $bound, grp('Inner', 'Inner', $branch));
my $odd = grp('Odd', 'Odd', $pc, $pool);
my $withself = grp('Mixed', 'Mixed', $pc, $self);

my $https = svc('Https', 'tcp', 'HTTPS', 443);
my $web = svc('Web', 'tcp', 'Intranet', 8080, 8090);
my $both = svc('Both', 'tcpudp', 'Directory', 389);
my $sip = svc('Sip', 'udp', 'SIP', 5062);
my $ping = obj('Ping', 'service/icmp', name => 'ping', type => 8, code => 0);
my $gre = obj('Gre', 'service/ip', name => 'Tunnel', proto => 47);
my $esp = obj('Esp', 'service/esp', name => 'Odd ESP', spi_low => 256);
my $services = obj('Services', 'service/group', name => 'Office services', members => [$https, $web, $ping], types => []);
my $hours = obj('Hours', 'time/recurring', name => 'Office hours', start_time => '08:00:00', end_time => '18:30:00', weekdays => ['Mon', 'Tue', 'Fri']);
my $once = obj('Once', 'time/single', name => 'Move', start => 'x', end => 'y');

my @rules = (
	rule('plain', 'accept', [$office], [$https, $services], [$any], group => 'Internet', comment => 'Everybody', log => 1),
	rule('timed', 'accept', ["REF_IntN"], [$both], [$six], time => $hours),
	rule('dropped', 'drop', [$odd], [$anysvc], [$dns]),
	rule('later', 'accept', ["REF_IntN"], [$anysvc], [$dns]),
	rule('beside', 'accept', [$pc, $empty], [$web], [$branch]),
	rule('nobody', 'accept', [$empty], [$web], [$branch]),
	rule('own', 'accept', ["REF_IntA"], [$web], [$branch]),
	rule('mixed', 'accept', [$withself], [$web], [$branch]),
	rule('mac', 'accept', [$pc], [$web], [$branch], source_mac_addresses => 'REF_Macs'),
	rule('single', 'accept', [$pc], [$web], [$branch], time => $once),
	rule('new', 'accept', [$pc], [$web], [$branch], condition_of_2030 => 'only on Sundays'),
	rule('odd', 'accept', [$pool], [$esp], [$branch]),
	rule('off', 'reject', [$range], [$sip, $gre], [$any], status => 0),
	rule('auto', 'accept', [$pc], [$web], [$branch], auto => 1, auto_type => 'vpn'),
);
rule('lost', 'accept', [$any], [$anysvc], [$any]);
rule('made', 'accept', [$any], [$https], [$bound], auto => 1, auto_type => 'nat', direction => 'in');
sub nat { my ($r, $mode, $s, $v, $d, %d) = @_; obj($r, 'packetfilter/nat', name => $r, mode => $mode, source => $s, service => $v, destination => $d, status => 1, log => 0, group => '', auto_pfrule => 0, auto_pf_in => '',
	source_nat_address => '', source_nat_service => '', destination_nat_address => '', destination_nat_service => '', ipsec => 0, %d) }
my @nat = (
	nat('publish', 'dnat', $any, $https, 'REF_SecondA', destination_nat_address => $bound, auto_pfrule => 1, auto_pf_in => 'REF_auto'),
	nat('leave', 'snat', $pc, $anysvc, $any, source_nat_address => 'REF_SecondA'),
	nat('tunnel', 'dnat', $any, $https, 'REF_ExtA', destination_nat_address => $pc, ipsec => 1),
	nat('pooled', 'dnat', $any, $web, 'REF_ExtA', destination_nat_address => $pool),
	obj('oneone', 'packetfilter/1to1nat', name => 'oneone', mode => 'mapdst', source => $any, service => $anysvc, destination => $branch, map_to => net('Other', 'Other', '10.9.0.0', 22), status => 1, log => 0, group => '', auto_pfrule => 0),
);
my @masq = (obj('masq', 'packetfilter/masq', name => 'masq', source => 'REF_IntN', source_nat_interface => $ext, additional_address => '', status => 1),
	obj('masq2', 'packetfilter/masq', name => 'masq2', source => $branch, source_nat_interface => $ext, additional_address => $second, status => 1));
my @routes = (obj('route', 'route/static', name => 'route', type => 'host', network => $branch, target => $router, metric => 5, status => 1));

obj('User', 'aaa/user', name => 'somebody', loc => 'local', md4 => 'MARKER', pass => 'MARKER');
obj('Key', 'ca/host_key_cert', name => 'key', key => 'MARKER', certificate => 'MARKER');
obj('Psk', 'ipsec_remote_auth/psk', name => 'psk', psk => 'MARKER');
$o{REF_Pc}{data}{reverse_dns} = 'MARKER';
$o{REF_Pc}{MARKER} = 'MARKER';
my $b = { objects => \%o, lastchange => {}, perm => {}, version => 0,
	snapshot => { version => '9.509003', timestamp => '1700000000', product => 'ASG', username => 'MARKER', comment => 'MARKER' },
	main => { packetfilter => { rules => \@rules, rules_auto => ['REF_made'] }, nat => { rules => \@nat }, masq => { rules => \@masq }, routes => { static => \@routes, policy => [] },
		interfaces => { interfaces => [$ext, $int, $lab] }, snmp => { community => 'MARKER' } } };
open my $f, '>:raw', 'invented.abf.bin' or die; print $f freeze($b); close $f;
