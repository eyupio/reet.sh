- **A code no longer replaces an enrolled machine by name**: enrolling with a code under the name of a machine that is
  already enrolled is refused, says so, and leaves the code unspent. Only `reet agent enroll --again` replaces a machine
  in place, and it needs the new reet on that machine. To reuse a name, remove the old machine under Machines first.
