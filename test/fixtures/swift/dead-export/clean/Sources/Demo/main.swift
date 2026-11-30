// The entry: code at the top level of main.swift runs when the program starts.
let greeter: Greeter = politeGreeter()
print(greeter.greet("world"))
print(Counter().names())
print(politeGreeter(formal: true).greet("you"))
print(["a"].map(greeting))
later(1) { print("done") }
print(CardScreen())
