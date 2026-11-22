from unsloth import FastLanguageModel

model, tokenizer = FastLanguageModel.from_pretrained(
    model_name="lora_adapter",
    max_seq_length=2048,
    load_in_4bit=True,
)
model.save_pretrained_gguf("gguf", tokenizer, quantization_method="q4_k_m")
