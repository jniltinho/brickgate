jit.off()
HOME_NET = '10.0.0.0/24 10.0.20.0/24 fd00:1::/64 fd00:20:1::/64'
EXTERNAL_NET = 'any'
include '/usr/lib/brickgate-snort/etc/snort_defaults.lua'
process = { }
stream = { }
stream_ip = { }
stream_icmp = { }
stream_tcp = { }
stream_udp = { }
normalizer = { ip4 = nil, tcp = { ips = true } }
network = { checksum_eval = 'none' }
dns = { }
imap = { }
pop = { }
rpc_decode = { }
sip = { }
ssh = { }
ssl = { }
telnet = { }
dce_smb = { }
dce_tcp = { }
dce_udp = { }
smtp = default_smtp
ftp_server = default_ftp_server
ftp_client = { }
ftp_data = { }
http_inspect = { }
http2_inspect = { }
js_norm = default_js_norm
file_id = { }
wizard = default_wizard
binder =
{
    { when = { proto = 'udp', ports = '53', role = 'server' }, use = { type = 'dns' } },
    { when = { proto = 'tcp', ports = '53', role = 'server' }, use = { type = 'dns' } },
    { when = { proto = 'tcp', ports = '111', role = 'server' }, use = { type = 'rpc_decode' } },
    { when = { proto = 'tcp', service = 'dcerpc' }, use = { type = 'dce_tcp' } },
    { when = { proto = 'udp', service = 'dcerpc' }, use = { type = 'dce_udp' } },
    { when = { service = 'http' }, use = { type = 'http_inspect' } },
    { when = { service = 'http2' }, use = { type = 'http2_inspect' } },
    { when = { service = 'dns' }, use = { type = 'dns' } },
    { when = { service = 'ssl' }, use = { type = 'ssl' } },
    { when = { service = 'smtp' }, use = { type = 'smtp' } },
    { when = { service = 'ssh' }, use = { type = 'ssh' } },
    { when = { service = 'sip' }, use = { type = 'sip' } },
    { when = { service = 'ftp' }, use = { type = 'ftp_server' } },
    { when = { service = 'ftp-data' }, use = { type = 'ftp_data' } },
    { when = { service = 'imap' }, use = { type = 'imap' } },
    { when = { service = 'pop3' }, use = { type = 'pop' } },
    { when = { service = 'telnet' }, use = { type = 'telnet' } },
    { when = { service = 'sunrpc' }, use = { type = 'rpc_decode' } },
    { when = { service = 'netbios-ssn' }, use = { type = 'dce_smb' } },
    { use = { type = 'wizard' } }
}
references = default_references
classifications = default_classifications
search_engine = { search_method = 'hyperscan' }
ips =
{
    mode = 'inline',
    default_rule_state = 'no',
    enable_builtin_rules = false,
    variables = default_variables,
    include = '/etc/ips.rules',
    states = [[
block ( gid:1; sid:1999999999; enable:yes; )
block ( gid:1; sid:9000001; enable:yes; )
alert ( gid:1; sid:9000002; enable:yes; )
]]
}
alert_json = { fields = 'seconds action gid sid rev msg class proto src_addr src_port dst_addr dst_port' }
