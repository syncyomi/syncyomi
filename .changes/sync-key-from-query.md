---
type: fix
---
A sync client that sends its API key in the address (`?apikey=`) instead of the header now has its library stored under that key. Before, it was filed under no key at all. Sync requests without a key are refused.
