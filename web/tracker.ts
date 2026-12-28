// Adapted from ttu/emergency-supply-tracker 1fc0c98. See tracker.LICENSE.
// Dutch water guidance counts each child as one person.
type HouseholdConfig = {
  adults: number;
  children: number;
  pets: number;
  supplyDurationDays: number;
};
type RecommendedItemDefinition = {
  baseQuantity: number;
  scaleWithPeople?: boolean;
  scaleWithPets?: boolean;
  scaleWithDays?: boolean;
};
const ADULT_REQUIREMENT_MULTIPLIER = 1,
  CHILDREN_REQUIREMENT_MULTIPLIER = 1,
  PET_REQUIREMENT_MULTIPLIER = 1;
/**
 * Calculate household multiplier based on adults, children, and supply duration.
 * @param config - Household configuration
 * @param childrenMultiplier - Optional multiplier for children (Dutch planning baseline: 1)
 */
export function calculateHouseholdMultiplier(
  config: HouseholdConfig,
  childrenMultiplier: number = CHILDREN_REQUIREMENT_MULTIPLIER,
): number {
  const peopleMultiplier =
    config.adults * ADULT_REQUIREMENT_MULTIPLIER +
    config.children * childrenMultiplier;
  return peopleMultiplier * config.supplyDurationDays;
}

/**
 * Calculate recommended quantity for an item based on household configuration.
 * @param item - Recommended item definition
 * @param household - Household configuration
 * @param childrenMultiplier - Optional multiplier for children (Dutch planning baseline: 1)
 */
export function calculateRecommendedQuantity(
  item: RecommendedItemDefinition,
  household: HouseholdConfig,
  childrenMultiplier: number = CHILDREN_REQUIREMENT_MULTIPLIER,
): number {
  // Use regular number for calculations (Quantity is for storage/input boundaries)
  let qty: number = item.baseQuantity;

  if (item.scaleWithPeople) {
    const peopleMultiplier =
      household.adults * ADULT_REQUIREMENT_MULTIPLIER +
      household.children * childrenMultiplier;
    qty *= peopleMultiplier;
  }

  if (item.scaleWithPets) {
    qty *= household.pets * PET_REQUIREMENT_MULTIPLIER;
  }

  if (item.scaleWithDays) {
    qty *= household.supplyDurationDays;
  }

  return Math.ceil(qty);
}

type DateOnly = string;
const MS_PER_DAY = 86400000;
const parseDateOnly = (d: DateOnly) => new Date(d + "T00:00:00Z");
const getTodayDateOnly = () => {
  const d = new Date();
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 10);
};
export function getDaysUntilExpiration(
  expirationDate?: DateOnly,
  neverExpires?: boolean,
): number | undefined {
  if (neverExpires || !expirationDate) return undefined;

  const today = getTodayDateOnly();
  const expiration = parseDateOnly(expirationDate);
  const todayDate = parseDateOnly(today);
  const diffTime = expiration.getTime() - todayDate.getTime();
  return Math.ceil(diffTime / MS_PER_DAY);
}
