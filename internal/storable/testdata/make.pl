# Invented data in every form that the reader knows: perl make.pl, in this directory
use strict; use Storable qw(freeze nfreeze nstore store);
my $shared = { name => 'shared' };
my $loop = []; push @$loop, $loop;
my $d = { text => 'plain', long => 'x' x 300, utf8 => "S\x{e3}o Paulo \x{20ac}", none => undef, small => -5, large => 70000, huge => 5000000000,
	real => 1.5, list => [1, 'two', undef], empty => [], one => $shared, two => $shared, object => bless({ a => 1 }, 'Some::Class'), again => bless([2], 'Some::Class'),
	reference => \\'deep', loop => $loop, "k\x{e9}y\x{20ac}" => 1 };
for (['native', freeze($d)], ['network', nfreeze($d)]) { open my $f, '>:raw', "$_->[0].bin" or die; print $f $_->[1]; close $f }
nstore $d, 'file.bin';
$Storable::Deparse = 1;
{ local $Storable::Deparse = 1; open my $f, '>:raw', 'code.bin' or die; print $f freeze({ x => sub { 1 } }); close $f }
