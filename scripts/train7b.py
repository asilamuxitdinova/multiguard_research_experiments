from unsloth import FastLanguageModel
from unsloth.chat_templates import train_on_responses_only
from datasets import load_dataset
from trl import SFTConfig, SFTTrainer

MODEL = "unsloth/Qwen2.5-Coder-7B-Instruct"

model, tokenizer = FastLanguageModel.from_pretrained(
    model_name=MODEL,
    max_seq_length=2048,
    load_in_4bit=True,
)

model = FastLanguageModel.get_peft_model(
    model,
    r=16,
    lora_alpha=16,
    lora_dropout=0,
    target_modules=["q_proj", "k_proj", "v_proj", "o_proj", "gate_proj", "up_proj", "down_proj"],
    bias="none",
    use_gradient_checkpointing="unsloth",
    random_state=3407,
)

data = load_dataset("json", data_files="data/train_merged.jsonl", split="train")
data = data.map(
    lambda ex: {"text": tokenizer.apply_chat_template(ex["messages"], tokenize=False)},
    remove_columns=["messages"],
)
split = data.train_test_split(test_size=0.1, seed=3407)

lengths = [len(tokenizer(t)["input_ids"]) for t in data["text"]]
print(f"examples: {len(data)}  train: {len(split['train'])}  val: {len(split['test'])}")
print(f"tokens per example: max {max(lengths)}, avg {sum(lengths) // len(lengths)}")

trainer = SFTTrainer(
    model=model,
    processing_class=tokenizer,
    train_dataset=split["train"],
    eval_dataset=split["test"],
    args=SFTConfig(
        dataset_text_field="text",
        per_device_train_batch_size=4,
        gradient_accumulation_steps=2,
        num_train_epochs=2,
        learning_rate=2e-4,
        warmup_steps=5,
        lr_scheduler_type="linear",
        optim="adamw_8bit",
        weight_decay=0.01,
        logging_steps=5,
        eval_strategy="steps",
        eval_steps=10,
        seed=3407,
        output_dir="outputs_7b",
        report_to="none",
    ),
)

trainer = train_on_responses_only(
    trainer,
    instruction_part="<|im_start|>user\n",
    response_part="<|im_start|>assistant\n",
)

trainer.train()

model.save_pretrained("lora_adapter_7b")
tokenizer.save_pretrained("lora_adapter_7b")
print("saved to lora_adapter_7b/")
