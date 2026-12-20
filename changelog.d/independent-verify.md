- **Gaffer accepts only an independent verify**: Gaffer now accepts a delivery by itself only when its verify stage ran
  on another agent, or another model, than the stages that did the work. Otherwise the delivery waits for you and says
  why. The verify stage now takes your crew's heavy worker instead of the standard one, so a crew whose heavy and
  standard workers differ keeps Gaffer accepting as before.
