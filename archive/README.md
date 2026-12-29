# Older Genkit experiments

Small demos from before this repository became a support agent. They are a separate Go module, so they do not affect the build, checks or dependencies of the agent.

```
cd archive
cp .env.example .env
go run ./cmd/service-genkit
```

Put your Gemini key into `API_KEY` in `archive/.env`. Run the commands from this folder.

| Command | Shows |
|---|---|
| `./cmd/agent-sequential` | Several steps, one after the other |
| `./cmd/agent-conditional` | A step that decides what runs next |
| `./cmd/agent-parallel-tools` | Tools that run at the same time |
| `./cmd/agent-iterative-refinement` | An answer improved over several rounds |
| `./cmd/service-genkit` | Text, recipe, blog, image and marketing services |

## Notes


Reference: https://genkit.dev/docs/get-started/?lang=go

Code: https://github.com/firebase/genkit/tree/main/go

Creativity Parameters for LLMs: https://genkit.dev/docs/models/?lang=go#parameters-that-control-creativity-1

Temperature

LLMs are fundamentally token-predicting machines. For a given sequence of tokens (such as the prompt) an LLM predicts, for each token in its vocabulary, the likelihood that the token comes next in the sequence. The temperature is a scaling factor by which these predictions are divided before being normalized to a probability between 0 and 1.

Low temperature values—between 0.0 and 1.0—amplify the difference in likelihoods between tokens, with the result that the model will be even less likely to produce a token it already evaluated to be unlikely. This is often perceived as output that is less creative. Although 0.0 is technically not a valid value, many models treat it as indicating that the model should behave deterministically, and to only consider the single most likely token.

High temperature values—those greater than 1.0—compress the differences in likelihoods between tokens, with the result that the model becomes more likely to produce tokens it had previously evaluated to be unlikely. This is often perceived as output that is more creative. Some model APIs impose a maximum temperature, often 2.0.

TopP

Top-p is a value between 0.0 and 1.0 that controls the number of possible tokens you want the model to consider, by specifying the cumulative probability of the tokens. For example, a value of 1.0 means to consider every possible token (but still take into account the probability of each token). A value of 0.4 means to only consider the most likely tokens, whose probabilities add up to 0.4, and to exclude the remaining tokens from consideration.

TopK

Top-k is an integer value that also controls the number of possible tokens you want the model to consider, but this time by explicitly specifying the maximum number of tokens. Specifying a value of 1 means that the model should behave deterministically.

