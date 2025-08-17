import { ethers } from 'hardhat';
import { AaveV3BNB } from '@bgd-labs/aave-address-book';

async function main() {
  const AaveV3Flashloan = await ethers.getContractFactory('AaveV3Flashloan');
  const flashloan = await AaveV3Flashloan.deploy(AaveV3BNB.POOL);

  await flashloan.deployed();

  console.log(`AaveV3Flashloan deployed to: ${flashloan.address}`);
}

main()
  .then(() => process.exit(0))
  .catch(error => {
    console.error(error);
    process.exit(1);
  });
