"""Trains the router: the recognizer's network with one class per routed family
plus none, trained so every time step of a line names the line's family. The
engine averages the steps' log-probabilities and picks the best family, which
needs no operation the recognizers do not already use.

Usage: python train_router.py OUTDIR --data data/router [--width 0.5 --steps 15000] [--init CKPT]
       [--add data/router-sea --learn sea --keep data/western-phonetic]

With --add, the lines of --add and those of the family --learn names learn their
label. Every other line learns the scores the --init router gives it.
"""
import argparse
import copy
import json
import os
import sys
import time

import torch

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from families import ROUTED  # noqa: E402
from model import Recognizer  # noqa: E402
from train import Fixed, prefetched  # noqa: E402

LABELS = ROUTED + ["none"]


def line_scores(logp, ilen):
    """Mean log-probability per class over each line's valid steps, (N, C)."""
    t = logp.shape[1]
    mask = (torch.arange(t, device=logp.device)[None, :] < ilen.to(logp.device)[:, None]).float()
    return (logp * mask[..., None]).sum(1) / mask.sum(1, keepdim=True).clamp(min=1)


# The shares of the steps that take a batch of --add and of --keep too.
ADD, KEEP = 0.34, 0.25


def step_mean(v, ilen):
    """Mean of v, (N, T), over the valid steps of every line."""
    mask = (torch.arange(v.shape[1], device=v.device)[None, :] < ilen.to(v.device)[:, None]).float()
    return (v * mask).sum() / mask.sum()


def label_loss(logp, y):
    return -logp.gather(2, y[:, None, None].expand(-1, logp.shape[1], 1)).squeeze(2)


def score_loss(logp, old):
    """How far each step's scores are from the old router's, the low ones too. The
    engine goes by the lead over the runner-up, and a KL divergence gives the
    runner-up almost no weight."""
    return torch.nn.functional.smooth_l1_loss(logp.clamp(min=-25), old.clamp(min=-25), reduction="none").mean(2)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("out")
    ap.add_argument("--data", required=True, nargs="+", help="pre-rendered router sets")
    ap.add_argument("--width", type=float, default=0.5)
    ap.add_argument("--steps", type=int, default=15000)
    ap.add_argument("--lr", type=float, help="peak learning rate, 3e-3 from scratch and 1e-3 with --init")
    ap.add_argument("--init", help="router checkpoint to fine-tune from")
    ap.add_argument("--add", nargs="+", help="sets of new lines for --init to learn")
    ap.add_argument("--learn", choices=ROUTED, help="with --add, the family whose lines learn their label")
    ap.add_argument("--keep", nargs="+", help="with --add, sets of any family whose lines only keep their scores")
    ap.add_argument("--device", default="mps" if torch.backends.mps.is_available() else "cpu")
    a = ap.parse_args()
    if a.add and not (a.init and a.learn):
        ap.error("--add needs --init and --learn")
    if a.keep and not a.add:
        ap.error("--keep needs --add")
    os.makedirs(a.out, exist_ok=True)
    torch.manual_seed(0)
    dev = torch.device(a.device)
    model = Recognizer(len(LABELS), a.width, "ctx")
    if a.init:
        ck = torch.load(a.init, map_location="cpu", weights_only=False)
        if ck["labels"] != LABELS or ck["width"] != a.width:
            sys.exit(f"--init {a.init}: its labels or width differ from this run's")
        model.load_state_dict(ck["model"])
    model.to(dev)
    if a.add:
        old = copy.deepcopy(model).eval().requires_grad_(False)
        added = iter(prefetched(Fixed(a.add)))
        kept = iter(prefetched(Fixed(a.keep))) if a.keep else None
    lr = a.lr or (1e-3 if a.init else 3e-3)
    opt = torch.optim.AdamW(model.parameters(), lr=lr, weight_decay=1e-4)
    sched = torch.optim.lr_scheduler.OneCycleLR(opt, max_lr=lr, total_steps=a.steps, pct_start=0.05)
    meta = {"width": a.width, "arch": "ctx", "head": "full", "classes": len(LABELS), "alphabet": "",
            "labels": LABELS, "family": "router"}
    log = open(os.path.join(a.out, "log.jsonl"), "a")
    t0, run, hits, seen = time.time(), 0.0, 0, 0
    for step, (x, tg, il, tl, _) in enumerate(prefetched(Fixed(a.data)), 1):
        model.train(not a.add)  # with --add the batch norms keep their statistics
        logp = model(x.to(dev), il)  # (N, T, C)
        y = tg.to(dev)  # one label per line
        scores = line_scores(logp, il)
        # Every valid step learns the line's family.
        loss = label_loss(logp, y)
        if a.add:
            learns = (y == ROUTED.index(a.learn))[:, None]
            loss = torch.where(learns, loss, score_loss(logp, old(x.to(dev), il)))
        loss = step_mean(loss, il)
        if a.add and step * ADD % 1 < ADD:
            ax, atg, ail, _, _ = next(added)
            loss = loss + step_mean(label_loss(model(ax.to(dev), ail), atg.to(dev)), ail)
        if a.keep and step * KEEP % 1 < KEEP:
            kx, _, kil, _, _ = next(kept)
            loss = loss + step_mean(score_loss(model(kx.to(dev), kil), old(kx.to(dev), kil)), kil)
        opt.zero_grad(set_to_none=True)
        loss.backward()
        if a.add:
            torch.nn.utils.clip_grad_norm_(model.parameters(), 5.0)
        opt.step()
        sched.step()
        run = 0.98 * run + 0.02 * loss.item() if step > 1 else loss.item()
        hits += (scores.argmax(1) == y).sum().item()
        seen += len(y)
        if step % 1000 == 0 or step == a.steps:
            rec = {"step": step, "loss": round(run, 4), "train_line_acc": round(hits / seen, 4),
                   "min": round((time.time() - t0) / 60, 1)}
            hits = seen = 0
            print(json.dumps(rec), flush=True)
            log.write(json.dumps(rec) + "\n")
            log.flush()
            torch.save(dict(meta, model=model.state_dict(), step=step), os.path.join(a.out, "last.pt"))
        if step >= a.steps:
            break


if __name__ == "__main__":
    main()
