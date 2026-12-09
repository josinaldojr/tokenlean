package My::Util;
use strict;
use warnings;

# Trim whitespace.
sub trim {
    my ($s) = @_;
    $s =~ s/^\s+|\s+$//g;
    return $s;
}

sub join_all {
    my $sep = shift;
    return join($sep, @_);
}

package My::Other;

sub new { my $class = shift; return bless {}, $class; }

1;
