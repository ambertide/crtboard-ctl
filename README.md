# crtboardctl

Crtboardctl is the program used to run the crtboard daemon on the
host computer so that it can proxy your local data through crt.amberti.de
to the gateway

## Auth

There is a bit of a complex auth flow when using crtboardd,
when you run

```
crtboardctl pair
``` 

You will be redirected to `crt.amberti.de/pair`, notably
`crtboardd` creates a PuK/PrK for itself and sends you with
the `PuK` to `crt.amberti.de`, which then creates a second
set of PuK/PrK for the browser, saves the server's PuK and
send its own PuK to server, which in turn saves the server's
PuK.

At the end of this ceremony:

1. Server has its own private key and the client's public key
2. Client has its own private key and the server's public key

Subsequently on websocket connections

1. Server sends a random number which the client signs
2. Client sends a random number which the server signs
3. Afterwards, each sides transmissions are signed with
   the other side's keys.