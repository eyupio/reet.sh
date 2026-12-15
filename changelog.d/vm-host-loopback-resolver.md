- **VMs resolve names on a host with a loopback resolver**: A machine whose only name server is its own loopback stub
  (the usual Ubuntu set-up) now gives its VMs the name servers behind the stub, so `reet agent vm prepare` no longer
  fails at installing packages. If there is none to give, `reet agent vm status` says so.
