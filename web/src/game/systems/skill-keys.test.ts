import { describe, expect, it, vi } from 'vitest';

import { RequestError } from '@/net/socket';
import type { Stage } from '@/progression/skills';
import { ERR, errorText } from '@/protocol/errors';
import type { Cooldown } from '@/state/skill-bar';

import { SkillKeys } from './skill-keys';
import type { Caster } from './skill-keys';

/** A bar of Strike, Spark, Second Wind and Throw, or the slots given, at 50 ms ticks; action.stages lists the stage each press began with; a key offers what chain.live gives for its root, else the root, and a skill in chain.unkeyable can't stand on a key; chain.remembered lists each hit noted, and chain.forgotten counts the undos; each use waits until its answer is settled by hand. A skill may start until action.free says otherwise, and then its press is held in action.held; one short of energy waits for an attack's count while action.counting, held in action.awaiting. spend counts the costs taken off and given back. */
function keys(
  caster: Partial<Caster> = {},
  town = false,
  slots: readonly string[] = ['strike', 'spark', 'second_wind', 'throw', '', 'heal', '', ''],
  notStarted = false,
  diving = false,
) {
  let now = 1000;
  const action = {
    free: true,
    held: null as (() => void) | null,
    counting: false,
    awaiting: null as (() => void) | null,
    begun: 0,
    stages: [] as Stage[],
    givenBack: 0,
  };
  const spend = { spent: [] as number[], refunded: 0 };
  const chain = {
    live: {} as Record<string, string>,
    unkeyable: new Set<string>(),
    remembered: [] as string[],
    forgotten: 0,
  };
  const cooldowns: Record<string, Cooldown> = {};
  const answers: { resolve: () => void; reject: (err: Error) => void }[] = [];
  const use = vi.fn<(skill: string, root: string) => Promise<unknown>>(
    () =>
      new Promise<unknown>((resolve, reject) =>
        answers.push({ resolve: () => resolve({}), reject }),
      ),
  );
  const notice = vi.fn();
  const k = new SkillKeys({
    slots: () => slots,
    caster: () => ({
      invested: { strike: 1, spark: 10, second_wind: 2, heal: 1 },
      traits: {},
      energy: 10,
      cooldownSpeed: 0,
      dead: false,
      cantAct: false,
      silenced: false,
      held: false,
      hurt: true,
      feet: { x: 10, y: 0, z: 10 },
      hurtAllies: [],
      ...caster,
    }),
    inTown: () => town,
    notStarted: () => notStarted,
    diving: () => diving,
    tickMs: 50,
    now: () => now,
    cooldowns: () => cooldowns,
    cool: (skill, c) => {
      if (c) cooldowns[skill] = c;
      else delete cooldowns[skill];
    },
    keyable: (skill) => !chain.unkeyable.has(skill),
    live: (root) => chain.live[root] ?? root,
    remember: (skill) => {
      chain.remembered.push(skill);
      return () => {
        chain.forgotten++;
      };
    },
    use,
    notice,
    free: (again) => {
      action.held = action.free ? null : again;
      return action.free;
    },
    awaitCount: (again) => {
      action.awaiting = action.counting ? again : null;
      return action.counting;
    },
    begin: (_skill, stage) => {
      action.begun++;
      action.stages.push(stage);
      return () => {
        action.givenBack++;
      };
    },
    spend: (cost) => {
      spend.spent.push(cost);
      return () => {
        spend.refunded++;
      };
    },
  });
  return {
    k,
    use,
    notice,
    answers,
    cooldowns,
    action,
    spend,
    chain,
    wait: (ms: number) => {
      now += ms;
    },
  };
}

const settled = () => new Promise((r) => setTimeout(r, 0));

describe('SkillKeys', () => {
  // skill-traits.md section 5: a press predicts with the stage the world uses, the extra's once it's open.
  it('refuses a skill pressed in a dive, which is the action, with the world’s answer', () => {
    const { k, use, notice } = keys({}, false, undefined, false, true);
    k.press(0);
    expect(use).not.toHaveBeenCalled();
    expect(notice.mock.calls).toEqual([['You can’t act right now.']]);
  });

  it('predicts with the trait chosen once it’s open: Concussion’s 7 s cooldown, Whirlwind’s circle and Dive’s roll the way the player walks', () => {
    const { k, cooldowns, action } = keys(
      {
        invested: { strike: 25, slash_blast: 10, roll_back: 10 },
        traits: { strike: 'concussion', slash_blast: 'whirlwind', roll_back: 'dive' },
      },
      false,
      ['strike', 'slash_blast', 'roll_back'],
    );
    k.press(0);
    k.press(1);
    k.press(2);
    expect(cooldowns.strike).toEqual({ from: 1000, until: 8000 });
    expect(action.stages.map((s) => [s.name, s.shape?.kind, s.move?.toward])).toEqual([
      ['Crushing Blow', 'arc', undefined],
      ['Rending Blast', 'area', undefined],
      ['Tumble', undefined, 'heading'],
    ]);
  });

  it('predicts with the default while the extra isn’t open yet, or for a trait the skill lacks', () => {
    const { k, cooldowns, action } = keys(
      {
        invested: { strike: 24, slash_blast: 10 },
        traits: { strike: 'concussion', slash_blast: 'concussion' },
      },
      false,
      ['strike', 'slash_blast'],
    );
    k.press(0);
    k.press(1);
    expect(cooldowns.strike).toEqual({ from: 1000, until: 5500 });
    expect(action.stages.map((s) => s.shape?.kind)).toEqual(['arc', 'arc']);
  });

  it('uses the skill on the key, taking off its energy and starting its cooldown at once: 4.5 s of 50 ms ticks for Strike', () => {
    const { k, use, cooldowns, spend } = keys();
    k.press(0);
    expect(use).toHaveBeenCalledWith('strike', 'strike');
    expect(spend.spent).toEqual([2]);
    expect(cooldowns.strike).toEqual({ from: 1000, until: 5500 });
  });

  it('cooldown speed cuts the cooldown before it is counted in whole ticks', () => {
    const { k, cooldowns } = keys({ cooldownSpeed: 0.21 });
    k.press(1); // Spark's 5.625 s × 0.79 is 4443.75 ms: 89 ticks
    expect(cooldowns.spark).toEqual({ from: 1000, until: 5450 });
  });

  it('a key pressed again during the cooldown sends nothing and says so once, and once it ends it sends again', () => {
    const { k, use, notice, wait } = keys();
    k.press(0);
    wait(1000);
    k.press(0);
    wait(3499);
    k.press(0);
    expect(use).toHaveBeenCalledTimes(1);
    expect(notice.mock.calls).toEqual([['That skill isn’t ready yet.']]);
    wait(1);
    k.press(0);
    expect(use).toHaveBeenCalledTimes(2);
    wait(1);
    k.press(0); // the next cooldown says it again
    expect(notice).toHaveBeenCalledTimes(2);
  });

  it('says why a key did nothing: no points, a passive, damage in a town, or energy short', () => {
    const none = keys();
    none.k.press(3); // Throw has no points
    none.k.press(2); // Second Wind is passive
    expect(none.notice.mock.calls).toEqual([
      ['Put a point in that skill first.'],
      ['A passive skill is always on.'],
    ]);
    const town = keys({}, true);
    town.k.press(0);
    expect(town.notice).toHaveBeenCalledWith('You can’t use that in town.');
    // A status skill puts its status on foes, so a town refuses it too.
    const taunt = keys({ invested: { taunt: 1 } }, true, ['taunt']);
    taunt.k.press(0);
    expect(taunt.notice).toHaveBeenCalledWith('You can’t use that in town.');
    const short = keys({ energy: 1 }); // Bolt costs 2
    short.k.press(1);
    expect(short.notice).toHaveBeenCalledWith('Not enough energy.');
    const early = keys({}, false, undefined, true); // a match's round not yet under way
    early.k.press(5); // a heal too
    expect(early.notice).toHaveBeenCalledWith('Wait for the round to start.');
    for (const r of [none, town, taunt, short, early]) {
      expect(r.use).not.toHaveBeenCalled();
      expect(r.cooldowns).toEqual({});
      expect(r.spend.spent).toEqual([]);
    }
  });

  it('a status that stops acting, or skills alone, refuses a key as the world would, saying so once a stretch', () => {
    let held = { cantAct: true, silenced: false };
    const { k, notice, use, cooldowns, spend } = keys({
      get cantAct() {
        return held.cantAct;
      },
      get silenced() {
        return held.silenced;
      },
    });
    k.press(0);
    k.press(1);
    held = { cantAct: false, silenced: true };
    k.press(0);
    k.press(1);
    expect(notice.mock.calls).toEqual([
      ['You can’t act right now.'],
      ['You can’t use skills while silenced.'],
    ]);
    expect([use.mock.calls, cooldowns, spend.spent]).toEqual([[], {}, []]);
    held = { cantAct: false, silenced: false };
    k.press(0);
    expect(use).toHaveBeenCalledWith('strike', 'strike');
    held = { cantAct: true, silenced: false };
    k.press(1);
    expect(notice.mock.calls.at(-1)).toEqual(['You can’t act right now.']); // a new stretch is told again
  });

  it('a held player’s escape key breaks free through cant-act and silence, with no points in it; a pin stops no other skill, and unheld a break-free is refused', () => {
    let state = { held: true, cantAct: true, silenced: true }; // stunned and silenced
    const { k, notice, use, spend, chain } = keys(
      {
        get held() {
          return state.held;
        },
        get cantAct() {
          return state.cantAct;
        },
        get silenced() {
          return state.silenced;
        },
      },
      false,
      ['roll_back', 'strike'],
    );
    chain.live.roll_back = 'break_free';
    k.press(1);
    k.press(0);
    expect(notice.mock.calls).toEqual([['You can’t act right now.']]);
    expect(use.mock.calls).toEqual([['break_free', 'roll_back']]);
    expect(spend.spent).toEqual([0]);
    state = { held: true, cantAct: false, silenced: false }; // pinned
    k.press(1);
    expect(use.mock.calls.at(-1)).toEqual(['strike', 'strike']);
    state = { held: false, cantAct: false, silenced: false };
    k.press(0);
    expect(notice.mock.calls.at(-1)).toEqual([errorText(ERR.NOT_CONTROLLED)]);
    expect(use).toHaveBeenCalledTimes(2);
  });

  it('stunned again with the break-free cooling, the escape key, still offering it, sends nothing and says it is cooling, once', () => {
    const { k, notice, use, chain } = keys({ held: true, cantAct: true }, false, ['roll_back']);
    chain.live.roll_back = 'break_free';
    k.press(0);
    k.press(0);
    k.press(0);
    expect(use.mock.calls).toEqual([['break_free', 'roll_back']]);
    expect(notice.mock.calls).toEqual([[errorText(ERR.SKILL_COOLING_DOWN)]]);
  });

  it('a key short of energy says so once, until a press finds enough', () => {
    let energy = 1; // Bolt costs 2
    const { k, notice, use, wait } = keys({
      get energy() {
        return energy;
      },
    });
    k.press(1);
    k.press(1);
    expect(notice.mock.calls).toEqual([['Not enough energy.']]);
    energy = 2;
    k.press(1);
    expect(use).toHaveBeenCalledWith('spark', 'spark');
    wait(5650); // past Spark's cooldown
    energy = 0;
    k.press(1);
    expect(notice.mock.calls).toEqual([['Not enough energy.'], ['Not enough energy.']]);
  });

  it('an empty key, a dead player or no character yet does nothing', () => {
    for (const { k, use, notice } of [keys(), keys({ dead: true })]) {
      k.press(4);
      expect(use).not.toHaveBeenCalled();
      expect(notice).not.toHaveBeenCalled();
    }
    const dead = keys({ dead: true });
    dead.k.press(0);
    expect(dead.use).not.toHaveBeenCalled();
  });

  it('a refusal gives back the cooldown, the action and the energy and says the world’s words; no answer keeps them, as it may have landed', async () => {
    const refused = keys();
    refused.k.press(0);
    refused.answers[0]!.reject(new RequestError(ERR.NOT_ENOUGH_ENERGY, 'Not enough energy.'));
    await settled();
    expect(refused.cooldowns).toEqual({});
    expect(refused.action).toMatchObject({ begun: 1, givenBack: 1 });
    expect(refused.spend).toEqual({ spent: [2], refunded: 1 });
    expect(refused.notice).toHaveBeenCalledWith('Not enough energy.');
    const lost = keys();
    lost.k.press(0);
    lost.answers[0]!.reject(new RequestError('timeout', 'no response'));
    await settled();
    expect(lost.cooldowns.strike).toEqual({ from: 1000, until: 5500 });
    expect(lost.action).toMatchObject({ begun: 1, givenBack: 0 });
    expect(lost.spend).toEqual({ spent: [2], refunded: 0 });
    expect(lost.notice).not.toHaveBeenCalled();
  });

  it('a key whose chain gives a follow-up now uses it, naming the root, with the follow-up’s own points, cooldown and energy, and notes its hit', () => {
    const { k, use, cooldowns, spend, chain } = keys({ invested: { strike: 1, charge: 1 } });
    chain.live.strike = 'charge';
    k.press(0);
    expect(use).toHaveBeenCalledWith('charge', 'strike');
    expect([cooldowns, spend.spent, chain.remembered]).toEqual([
      { charge: { from: 1000, until: 11000 } }, // Charge's 10 s, not Strike's 4.5
      [3],
      ['charge'],
    ]);
  });

  it('a follow-up on a key of its own is refused before anything starts, as the world would', () => {
    const { k, use, notice, action, chain } = keys({}, false, ['charge']);
    chain.unkeyable.add('charge');
    k.press(0);
    expect(notice).toHaveBeenCalledWith('That follow-up isn’t ready.');
    expect([use.mock.calls.length, action.begun, chain.remembered]).toEqual([0, 0, []]);
  });

  it('a refused follow-up forgets the hit it noted; one with no answer keeps it, as it may have landed', async () => {
    const refused = keys({ invested: { strike: 1, charge: 1 } });
    refused.chain.live.strike = 'charge';
    refused.k.press(0);
    refused.answers[0]!.reject(
      new RequestError(ERR.SKILL_CHAIN_NOT_READY, 'That follow-up isn’t ready.'),
    );
    await settled();
    expect([refused.chain.forgotten, refused.cooldowns]).toEqual([1, {}]);
    expect(refused.notice).toHaveBeenCalledWith('That follow-up isn’t ready.');
    const lost = keys();
    lost.k.press(0);
    lost.answers[0]!.reject(new RequestError('timeout', 'no response'));
    await settled();
    expect(lost.chain.forgotten).toBe(0);
  });

  it('the world saying a skill isn’t ready keeps its cooldown, so the key doesn’t look ready, and gives the energy back', async () => {
    const { k, answers, cooldowns, notice, action, spend } = keys();
    k.press(0);
    answers[0]!.reject(new RequestError(ERR.SKILL_COOLING_DOWN, 'That skill isn’t ready yet.'));
    await settled();
    expect(cooldowns.strike).toEqual({ from: 1000, until: 5500 });
    expect(action.givenBack).toBe(1);
    expect(spend.refunded).toBe(1);
    expect(notice).toHaveBeenCalledWith('That skill isn’t ready yet.');
  });

  it('another skill already waiting gives the action back and undoes the cooldown, as this one never went', async () => {
    const { k, answers, cooldowns, action } = keys();
    k.press(0);
    answers[0]!.reject(
      new RequestError(ERR.SKILL_WAITING, 'Another skill is already waiting for its turn.'),
    );
    await settled();
    expect(cooldowns).toEqual({});
    expect(action.givenBack).toBe(1);
  });

  it('a key the action clock holds sends nothing, and pressed again at its moment is checked and timed then', () => {
    let energy = 10;
    const { k, use, cooldowns, notice, action, wait } = keys({
      get energy() {
        return energy;
      },
    });
    action.free = false;
    k.press(0);
    expect([use.mock.calls.length, action.begun]).toEqual([0, 0]);
    action.free = true;
    wait(300);
    action.held!();
    expect(use.mock.calls).toEqual([['strike', 'strike']]);
    expect(cooldowns.strike).toEqual({ from: 1300, until: 5800 });
    action.free = false;
    k.press(1);
    energy = 0;
    action.free = true;
    action.held!();
    expect(notice).toHaveBeenCalledWith('Not enough energy.');
    expect(use).toHaveBeenCalledTimes(1);
  });

  it('a key held for its moment counts the energy then: an attack’s gain that came meanwhile pays for it', () => {
    let energy = 0;
    const { k, use, notice, action } = keys({
      get energy() {
        return energy;
      },
    });
    action.free = false;
    k.press(0);
    expect(notice).not.toHaveBeenCalled();
    energy = 2; // the attack it waits on reached a mob
    action.free = true;
    action.held!();
    expect(use).toHaveBeenCalledWith('strike', 'strike');
    expect(notice).not.toHaveBeenCalled();
  });

  it('a key short while the attack it cuts is uncounted waits for the count, saying nothing, and goes when the count covers it', () => {
    let energy = 0;
    const { k, use, notice, action } = keys({
      get energy() {
        return energy;
      },
    });
    action.counting = true;
    k.press(0);
    expect([use.mock.calls.length, notice.mock.calls.length]).toEqual([0, 0]);
    energy = 2; // the Delta with the attack's gain, then its AttackUsed
    action.counting = false;
    action.awaiting!();
    expect(use).toHaveBeenCalledWith('strike', 'strike');
    expect(notice).not.toHaveBeenCalled();
  });

  it('after a whiff, the count leaves a waiting key short, and it says so once', () => {
    const { k, use, notice, action } = keys({ energy: 0 });
    action.counting = true;
    k.press(0);
    k.press(0); // mashed while it waits
    expect(notice).not.toHaveBeenCalled();
    action.counting = false;
    action.awaiting!();
    k.press(0);
    expect(notice.mock.calls).toEqual([['Not enough energy.']]);
    expect(use).not.toHaveBeenCalled();
  });

  it('a key the energy covers never waits for a count', () => {
    const { k, use, action } = keys({ energy: 2 });
    action.counting = true;
    k.press(0);
    expect(use).toHaveBeenCalledWith('strike', 'strike');
    expect(action.awaiting).toBeNull();
  });

  it('a cooldown ends at its time', () => {
    vi.useFakeTimers();
    try {
      const { k, cooldowns } = keys();
      k.press(0);
      vi.advanceTimersByTime(4499);
      expect(cooldowns.strike).toBeDefined();
      vi.advanceTimersByTime(1);
      expect(cooldowns).toEqual({});
    } finally {
      vi.useRealTimers();
    }
  });

  it('a late refusal leaves a newer cooldown alone', async () => {
    const { k, answers, cooldowns, wait } = keys();
    k.press(0);
    wait(4500);
    k.press(0);
    answers[0]!.reject(new RequestError(ERR.NOT_ENOUGH_ENERGY, 'Not enough energy.'));
    await settled();
    expect(cooldowns.strike).toEqual({ from: 5500, until: 10000 });
  });

  // Heal reaches 4.6875 m from the caster's middle to the nearest point of a body 0.375 m round: a member's feet up to 5.0625 m away on level ground.
  it.each([
    ['no one hurt', { hurt: false }, false],
    ['the caster hurt', {}, true],
    [
      'a party member hurt beside them',
      { hurt: false, hurtAllies: [{ x: 11, y: 0, z: 10 }] },
      true,
    ],
    [
      'a party member hurt at its edge',
      { hurt: false, hurtAllies: [{ x: 10, y: 0, z: 10 + 5.0625 }] },
      true,
    ],
    [
      'the hurt party members out of reach',
      {
        hurt: false,
        hurtAllies: [
          { x: 10 + 5.07, y: 0, z: 10 },
          { x: 10, y: 6, z: 10 },
        ],
      },
      false,
    ],
    ['a hurt party member not drawn yet', { hurt: false, hurtAllies: [null] }, true],
  ] as const)(
    'a heal with %s: goes %s, else says why so no action starts to be taken back',
    (_, caster, goes) => {
      const k = keys(caster);
      k.k.press(5);
      if (goes) {
        expect(k.use).toHaveBeenCalledWith('heal', 'heal');
      } else {
        expect([k.use.mock.calls.length, k.action.begun]).toEqual([0, 0]);
        expect(k.notice).toHaveBeenCalledWith('Your HP is already full.');
      }
    },
  );
});
